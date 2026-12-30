import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useSearchParams } from "react-router";
import { BerAI } from "../components/BerAI";
import {
  api,
  errorKey,
  type Action,
  type GroupsResponse,
  type MachineListItem,
  type Package,
  type Page,
  type Shell,
  type TransferSettings,
} from "../api/client";
import { useApi } from "../api/useApi";
import { useAuth } from "../auth/AuthProvider";
import { PlatformIcon } from "../components/Badges";
import { MachinePicker, type Target } from "../components/MachinePicker";
import { ROLLOUT_PRESETS, type RolloutPreset } from "../rollout";

import { BundleEditor, type BundleRow } from "../components/BundleEditor";
import { PackagePrompt } from "../components/PromptFields";
import type { Prompt } from "../components/prompt";
type Kind = "deploy_package" | "run_command" | "update_agent" | "bundle";

const KINDS: Kind[] = ["deploy_package", "run_command", "update_agent", "bundle"];
type Baseline = { name: string; steps: BundleRow["step"][] };
export function NewActionPage() {
  const [params] = useSearchParams();
  const source = params.get("baseline");
  const { t } = useTranslation();
  const [draft] = useApi<Baseline>(source ? `/api/v1/actions/${encodeURIComponent(source)}/baseline` : null);
  if (source && draft.status !== "ok")
    return draft.status === "error" ? (
      <div role="alert">{t(draft.error, { defaultValue: t("errors.unknown") })}</div>
    ) : (
      <p role="status">{t("common.loading")}</p>
    );
  return (
    <ActionForm key={source ?? "new"} baseline={source && draft.status === "ok" ? draft.data : undefined} />
  );
}
function ActionForm({ baseline }: { baseline?: Baseline }) {
  const { t } = useTranslation();
  const { can } = useAuth();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const canPkg = can("actions.deploy_package");
  const canCmd = can("actions.run_command");
  const canUpdate = can("agents.manage");
  const kindAllowed = (k: Kind) =>
    k === "bundle"
      ? canPkg || canCmd || can("actions.deploy_patch") || can("machines.manage")
      : k === "deploy_package"
        ? canPkg
        : k === "run_command"
          ? canCmd
          : canUpdate;
  // İstenen tür yoksa veya izin verilmiyorsa kullanıcının yapabildiği ilk tür seçilir.
  const requested = baseline ? "bundle" : (params.get("kind") as Kind | null);
  const [kind, setKind] = useState<Kind>(
    requested && KINDS.includes(requested) && kindAllowed(requested)
      ? requested
      : (KINDS.find(kindAllowed) ?? "deploy_package"),
  );
  // Ajan güncellemesi de kütüphanedeki bir paketi (ajanın MSI/PKG'si) kullanır.
  const usesPackage = kind !== "run_command" && kind !== "bundle";
  const [rows, setRows] = useState<BundleRow[]>(
    () =>
      baseline?.steps.map((step) => ({
        id: crypto.randomUUID(),
        step: step.prompt?.force ? { ...step, prompt: { ...step.prompt, force: false } } : step,
      })) ?? [],
  );
  const [prompt, setPrompt] = useState<Prompt>();
  const interactive =
    kind === "bundle" ? rows.some((r) => !!r.step.prompt) : kind === "deploy_package" && !!prompt;
  const [bundleId] = useState(() => crypto.randomUUID());
  const [bundleName, setBundleName] = useState(baseline?.name.slice(0, 120) ?? "");
  const [packageId, setPackageId] = useState(params.get("package") ?? "");
  const [shell, setShell] = useState<Shell>("powershell");
  const [command, setCommand] = useState("");
  const [name, setName] = useState("");
  const [timeout, setTimeoutSec] = useState(3600);
  const [bandwidth, setBandwidth] = useState(0);
  const [expires, setExpires] = useState(0);
  const [targets, setTargets] = useState<Target[]>([]);
  const [respectWindows, setRespectWindows] = useState(false);
  const [startAt, setStartAt] = useState("");
  const [groupIds, setGroupIds] = useState<string[]>(() =>
    (params.get("groups") ?? "").split(",").filter(Boolean),
  );
  const [allMachines, setAllMachines] = useState(false);
  const [retryCount, setRetryCount] = useState(0);
  const [retryDelay, setRetryDelay] = useState(30);
  const [groups] = useApi<GroupsResponse>("/api/v1/groups");
  const [rolloutPreset, setRolloutPreset] = useState<RolloutPreset>("none");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [packages, reloadPackages] = useApi<{ items: Package[] }>("/api/v1/packages");
  const [settings] = useApi<TransferSettings>("/api/v1/settings/transfer");
  const preset = baseline ? null : params.get("machines");
  const [presetResult, setPresetResult] = useState<{ preset: string; status: "ok" | "error" } | null>(null);
  const presetStatus = !preset ? "ok" : presetResult?.preset === preset ? presetResult.status : "loading";
  useEffect(() => {
    if (!preset) return;
    let cancelled = false;
    const ids = new Set(preset.split(",").filter(Boolean));
    async function loadPreset() {
      const found: MachineListItem[] = [];
      try {
        let page = 1;
        let total = 0;
        do {
          const result = await api<Page<MachineListItem>>(
            `/api/v1/machines?page_size=500&status=active&page=${page}`,
          );
          if (cancelled) return;
          total = result.total;
          for (const machine of result.items) {
            if (ids.delete(machine.id)) found.push(machine);
          }
          page++;
        } while (ids.size > 0 && (page - 1) * 500 < total);
        if (ids.size > 0) throw new Error("preset targets missing");
        setTargets(found);
        setPresetResult({ preset: preset!, status: "ok" });
      } catch {
        if (!cancelled) setPresetResult({ preset: preset!, status: "error" });
      }
    }
    void loadPreset();
    return () => {
      cancelled = true;
    };
  }, [preset]);

  const pkg = useMemo(
    () => (packages.status === "ok" ? packages.data.items.find((p) => p.id === packageId) : undefined),
    [packages, packageId],
  );
  const platforms = new Set(targets.map((m) => m.os_platform));
  const mismatch = usesPackage && pkg && targets.some((m) => m.os_platform !== pkg.platform);
  const shellOptions: Shell[] =
    platforms.size === 1 && platforms.has("darwin") ? ["zsh", "sh"] : ["powershell", "cmd"];
  const effectiveShell = shellOptions.includes(shell) ? shell : shellOptions[0]!;
  const limit = settings.status === "ok" ? settings.data.per_client_kbps : 0;
  const allowed = kindAllowed(kind);
  const packageOptions =
    packages.status !== "ok"
      ? []
      : kind === "update_agent"
        ? packages.data.items.filter((p) => p.installer === (p.platform === "windows" ? "msi" : "pkg"))
        : packages.data.items;

  // Bu sunucu sürümünün ajan paketi, dosya yüklemeden kütüphaneye eklenir ve seçilir.
  async function pickBundledAgent(platform: "windows" | "darwin") {
    setBusy(true);
    setError(null);
    try {
      const p = await api<Package>("/api/v1/agent-installers/library", {
        method: "POST",
        body: { platform },
      });
      reloadPackages();
      setPackageId(p.id);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : t("errors.unknown"));
    } finally {
      setBusy(false);
    }
  }

  const invalidSteps =
    !rows.length ||
    rows.some(({ step }) =>
      step.kind === "deploy_package"
        ? !packageOptions.some((p) => p.id === step.package_id)
        : step.kind === "run_command"
          ? !step.command.trim()
          : step.kind === "deploy_patch"
            ? !step.patches.length || step.patches.some((id) => !id)
            : !step.prompt.message.trim(),
    );
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !allowed || presetStatus !== "ok") return;
    if (kind === "bundle") {
      const scope = allMachines
        ? t("actions.wizard.allMachines")
        : [
            ...targets.map((m) => m.hostname),
            ...groupIds.map((id) =>
              groups.status === "ok" ? (groups.data.items.find((g) => g.id === id)?.name ?? id) : id,
            ),
          ].join(", ");
      if (
        invalidSteps ||
        !bundleName.trim() ||
        !scope ||
        !window.confirm(t("bundle.confirm", { name: bundleName, steps: rows.length, scope }))
      )
        return;
    }
    if (kind === "bundle" && rows.some((r) => r.step.prompt?.force) && !window.confirm(t("prompt.force")))
      return;
    setBusy(true);
    setError(null);
    try {
      const body: Record<string, unknown> = {
        kind,
        name: name.trim(),
        machine_ids: targets.map((m) => m.id).sort(),
        group_ids: [...groupIds].sort(),
        all_machines: allMachines,
        timeout_seconds: timeout,
      };
      if (kind === "deploy_package" && prompt) body.prompt = prompt;
      if (!interactive && retryCount > 0)
        Object.assign(body, { retry_count: retryCount, retry_delay_minutes: retryDelay });
      if (bandwidth > 0) body.bandwidth_kbps = bandwidth;
      if (expires > 0) body.expires_hours = expires;
      if (kind === "bundle")
        Object.assign(body, { name: bundleName.trim(), bundle_id: bundleId, steps: rows.map((r) => r.step) });
      else if (usesPackage) body.package_id = packageId;
      else Object.assign(body, { shell: effectiveShell, command });
      if (respectWindows) body.respect_windows = true;
      // datetime-local yerel saattir; sunucuya ISO (UTC) olarak gönderilir.
      if (startAt) body.not_before = new Date(startAt).toISOString();
      if (rolloutPreset !== "none") body.rollout = ROLLOUT_PRESETS[rolloutPreset];
      const a = await api<Action>("/api/v1/actions", { method: "POST", body });
      navigate(`/aksiyonlar/${a.id}`);
    } catch (err) {
      const invalid = err instanceof Error && "code" in err && err.code === "request.invalid";
      setError(invalid ? err.message : t(errorKey(err), { defaultValue: t("errors.unknown") }));
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <Link to="/aksiyonlar" className="back-link">
        ← {t("actions.title")}
      </Link>
      <header className="page-header">
        <h1>{t("actions.wizard.title")}</h1>
      </header>
      {error && (
        <div className="alert alert-danger" role="alert">
          {error}
        </div>
      )}
      {baseline && <p role="status">{t("bundle.freshTargets")}</p>}
      {presetStatus === "error" && (
        <div className="alert alert-danger" role="alert">
          {t("actions.wizard.presetError")}
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            onClick={() => {
              const next = new URLSearchParams(params);
              next.delete("machines");
              setTargets([]);
              setParams(next, { replace: true });
            }}
          >
            {t("actions.wizard.resetTargets")}
          </button>
        </div>
      )}
      <form className="stack" onSubmit={(e) => void submit(e)}>
        <section className="card">
          <div className="card-header">
            <h2>{t("actions.wizard.kind")}</h2>
          </div>
          <div className="card-body stack">
            <div className="choice-row" role="radiogroup">
              {KINDS.map((k) => {
                const ok = kindAllowed(k);
                return (
                  <label
                    key={k}
                    className={`choice${kind === k ? " active" : ""}`}
                    aria-disabled={!ok}
                    title={ok ? undefined : t("actions.wizard.noPermission")}
                  >
                    <input
                      type="radio"
                      name="kind"
                      value={k}
                      checked={kind === k}
                      disabled={!ok}
                      onChange={() => {
                        setKind(k);
                        setPackageId("");
                      }}
                    />
                    {t(`actions.kind.${k}`)}
                  </label>
                );
              })}
            </div>
            {kind === "bundle" ? (
              <BundleEditor
                rows={rows}
                setRows={setRows}
                busy={busy}
                packages={packageOptions}
                name={bundleName}
                setName={setBundleName}
                approval={settings.status === "ok" && settings.data.command_approval}
              />
            ) : usesPackage ? (
              <>
                <label className="field-inline">
                  <span className="muted small">{t("actions.wizard.package")}</span>
                  <select
                    className="select"
                    required
                    value={packageId}
                    onChange={(e) => setPackageId(e.target.value)}
                  >
                    <option value="">{t("actions.wizard.pickPackage")}</option>
                    {packageOptions.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} {p.version} ({t(`machines.platform.${p.platform}`)})
                      </option>
                    ))}
                  </select>
                </label>
                {kind === "update_agent" && <p className="hint">{t("actions.wizard.updateAgentHint")}</p>}
                {kind === "update_agent" && (
                  <div className="report-actions">
                    {(["windows", "darwin"] as const)
                      .filter((p) => platforms.size === 0 || platforms.has(p))
                      .map((p) => (
                        <button
                          key={p}
                          type="button"
                          className="btn btn-ghost btn-sm"
                          disabled={busy}
                          onClick={() => void pickBundledAgent(p)}
                        >
                          {t("actions.wizard.bundledAgent", { platform: t(`machines.platform.${p}`) })}
                        </button>
                      ))}
                  </div>
                )}
                {kind === "deploy_package" && <PackagePrompt value={prompt} edit={setPrompt} />}
              </>
            ) : (
              <>
                <label className="field-inline">
                  <span className="muted small">{t("actions.wizard.shell")}</span>
                  <select
                    className="select select-sm"
                    value={effectiveShell}
                    onChange={(e) => setShell(e.target.value as Shell)}
                  >
                    {shellOptions.map((s) => (
                      <option key={s} value={s}>
                        {s}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  <span className="muted small">{t("actions.wizard.command")}</span>
                  <textarea
                    className="textarea"
                    required
                    maxLength={32768}
                    value={command}
                    spellCheck={false}
                    onChange={(e) => setCommand(e.target.value)}
                  />
                  <span className="hint">{t("actions.wizard.commandHint")}</span>
                </label>
                {canCmd &&
                  can("machines.read") &&
                  (effectiveShell === "powershell" || effectiveShell === "cmd") && (
                    <BerAI
                      key={effectiveShell}
                      shell={effectiveShell}
                      onApply={(code) => {
                        if (!command.trim() || window.confirm(t("ai.replace"))) setCommand(code);
                      }}
                    />
                  )}
                {settings.status === "ok" && settings.data.command_approval && (
                  <div className="alert alert-info">{t("actions.wizard.approvalNote")}</div>
                )}
              </>
            )}
          </div>
        </section>

        <section className="card">
          <div className="card-header">
            <h2>{t("actions.wizard.targets", { count: targets.length })}</h2>
          </div>
          <div className="card-body stack">
            {presetStatus === "loading" ? (
              <p className="muted">{t("common.loading")}</p>
            ) : (
              <MachinePicker selected={targets} onAdd={(m) => setTargets((ts) => [...ts, m])} />
            )}
            {groups.status === "ok" && groups.data.items.length > 0 && (
              <fieldset className="day-picker">
                <legend>{t("actions.wizard.groups")}</legend>
                {groups.data.items.map((g) => (
                  <label key={g.id} className="check">
                    <input
                      type="checkbox"
                      className="checkbox"
                      checked={groupIds.includes(g.id)}
                      onChange={() =>
                        setGroupIds((ids) =>
                          ids.includes(g.id) ? ids.filter((x) => x !== g.id) : [...ids, g.id],
                        )
                      }
                    />
                    <span>
                      {g.name} <span className="muted small">({g.members})</span>
                    </span>
                  </label>
                ))}
              </fieldset>
            )}
            <label className="check">
              <input
                type="checkbox"
                className="checkbox"
                checked={allMachines}
                onChange={(e) => setAllMachines(e.target.checked)}
              />
              <span>
                {t("actions.wizard.allMachines")}
                <small className="muted block">{t("actions.wizard.allMachinesHint")}</small>
              </span>
            </label>
            {mismatch && (
              <div className="alert alert-danger">
                {t("actions.wizard.platformMismatch", { platform: t(`machines.platform.${pkg!.platform}`) })}
              </div>
            )}
            {targets.length === 0 ? (
              <p className="muted small">{t("actions.wizard.noTargets")}</p>
            ) : (
              <ul className="list-rows">
                {targets.map((m) => (
                  <li key={m.id}>
                    <PlatformIcon platform={m.os_platform} />
                    <span className="grow strong">{m.hostname}</span>
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      onClick={() => setTargets((ts) => ts.filter((x) => x.id !== m.id))}
                    >
                      {t("actions.wizard.remove")}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </section>

        <section className="card">
          <div className="card-header">
            <h2>{t("actions.wizard.options")}</h2>
          </div>
          <div className="card-body form-grid">
            {kind !== "bundle" && (
              <label>
                {t("actions.wizard.name")}
                <input
                  className="input input-sm"
                  maxLength={200}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </label>
            )}
            <label>
              {t("actions.wizard.timeout")}
              <input
                className="input input-sm"
                type="number"
                min={30}
                max={86400}
                value={timeout}
                onChange={(e) => setTimeoutSec(Number(e.target.value))}
              />
            </label>
            <label>
              {t("actions.wizard.bandwidth")}
              <input
                className="input input-sm"
                type="number"
                min={0}
                max={limit || undefined}
                placeholder={String(limit || "")}
                value={bandwidth || ""}
                onChange={(e) => setBandwidth(Number(e.target.value))}
              />
              <span className="hint">{t("actions.wizard.bandwidthHint", { kbps: limit })}</span>
            </label>
            <label>
              {t("actions.wizard.expires")}
              <input
                className="input input-sm"
                type="number"
                min={1}
                max={720}
                placeholder={settings.status === "ok" ? String(settings.data.default_expiry_hours) : ""}
                value={expires || ""}
                onChange={(e) => setExpires(Number(e.target.value))}
              />
            </label>
            <label>
              {t("actions.wizard.retry")}
              <span className="report-actions">
                <input
                  className="input input-sm"
                  type="number"
                  min={0}
                  max={5}
                  aria-label={t("actions.wizard.retryCount")}
                  disabled={interactive}
                  value={interactive ? 0 : retryCount}
                  onChange={(e) => setRetryCount(Number(e.target.value))}
                />
                <input
                  className="input input-sm"
                  type="number"
                  min={1}
                  max={1440}
                  aria-label={t("actions.wizard.retryDelay")}
                  disabled={interactive || retryCount === 0}
                  value={retryDelay}
                  onChange={(e) => setRetryDelay(Number(e.target.value))}
                />
              </span>
              <span className="hint">{t("actions.wizard.retryHint")}</span>
            </label>
            <label>
              {t("actions.wizard.startAt")}
              <input
                className="input input-sm"
                type="datetime-local"
                value={startAt}
                onChange={(e) => setStartAt(e.target.value)}
              />
              <span className="hint">{t("actions.wizard.startAtHint")}</span>
            </label>
            <label>
              {t("actions.wizard.rollout")}
              <select
                className="select select-sm"
                value={rolloutPreset}
                onChange={(e) => setRolloutPreset(e.target.value as RolloutPreset)}
              >
                {(Object.keys(ROLLOUT_PRESETS) as RolloutPreset[]).map((p) => (
                  <option key={p} value={p}>
                    {t(`actions.rolloutPreset.${p}`)}
                  </option>
                ))}
              </select>
              <span className="hint">{t("actions.wizard.rolloutHint")}</span>
            </label>
          </div>
          <div className="card-body">
            <label className="check">
              <input
                type="checkbox"
                className="checkbox"
                checked={respectWindows}
                onChange={(e) => setRespectWindows(e.target.checked)}
              />
              <span>
                {t("actions.wizard.respectWindows")}
                <small className="muted block">{t("actions.wizard.respectWindowsHint")}</small>
              </span>
            </label>
          </div>
        </section>

        <div className="report-actions">
          <button
            type="submit"
            className="btn btn-primary"
            disabled={
              busy ||
              presetStatus !== "ok" ||
              !allowed ||
              (targets.length === 0 && groupIds.length === 0 && !allMachines) ||
              Boolean(mismatch) ||
              (kind === "bundle"
                ? !bundleName.trim() || invalidSteps
                : usesPackage
                  ? !packageId
                  : !command.trim())
            }
          >
            {busy ? t("actions.wizard.submitting") : t("actions.wizard.submit")}
          </button>
        </div>
      </form>
    </div>
  );
}
