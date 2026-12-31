import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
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
import { ROLLOUT_PRESETS, type RolloutPreset } from "../rollout";
import type { WindowMeta } from "./windowContext";
import { PlatformIcon } from "./Badges";
import { BerAI } from "./BerAI";
import { BundleEditor, type BundleRow } from "./BundleEditor";
import type { Target } from "./MachinePicker";
import { MachineTargetList } from "./MachineTargetList";
import { NumberField } from "./NumberField";
import { promptProblem, restartStep, type Prompt } from "./prompt";
import { PackagePrompt, PromptFields } from "./PromptFields";

type Kind = "deploy_package" | "run_command" | "update_agent" | "bundle";
type Tab = "content" | "target" | "schedule" | "notify" | "restart" | "summary";
type Problem = { tab: Tab; text: string };

const KINDS: Kind[] = ["deploy_package", "run_command", "update_agent", "bundle"];
/** Özet ve listelerde adı tek tek yazılan en fazla hedef sayısı. */
const SHOWN_TARGETS = 50;
type Baseline = { name: string; steps: BundleRow["step"][] };
/** Adresteki virgüllü kimlik listesi; yinelenenler tek sayılır. */
const splitIds = (value: string | null) => [...new Set((value ?? "").split(",").filter(Boolean))];
type Props = {
  query: string;
  visible: boolean;
  onMeta: (meta: WindowMeta) => void;
  onDone: (actionId: string) => void;
};

export function ActionForm(props: Props) {
  const source = new URLSearchParams(props.query).get("baseline");
  const { t } = useTranslation();
  const [draft] = useApi<Baseline>(source ? `/api/v1/actions/${encodeURIComponent(source)}/baseline` : null);
  if (source && draft.status !== "ok")
    return (
      <div className="aw-body">
        {draft.status === "error" ? (
          <div className="alert alert-danger" role="alert">
            {t(draft.error, { defaultValue: t("errors.unknown") })}
          </div>
        ) : (
          <p role="status">{t("common.loading")}</p>
        )}
      </div>
    );
  return <Draft {...props} baseline={source && draft.status === "ok" ? draft.data : undefined} />;
}

function Draft({ query, visible, onMeta, onDone, baseline }: Props & { baseline?: Baseline }) {
  const { t } = useTranslation();
  const { can } = useAuth();
  const [params] = useState(() => new URLSearchParams(query));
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
  const [selecting, setSelecting] = useState(false);
  const [respectWindows, setRespectWindows] = useState(false);
  const [startAt, setStartAt] = useState("");
  const [groupIds, setGroupIds] = useState<string[]>(() => splitIds(params.get("groups")));
  const [allMachines, setAllMachines] = useState(false);
  const [retryCount, setRetryCount] = useState(0);
  const [retryDelay, setRetryDelay] = useState(30);
  const [groups] = useApi<GroupsResponse>("/api/v1/groups");
  const [rolloutPreset, setRolloutPreset] = useState<RolloutPreset>("none");
  const [busy, setBusy] = useState(false);
  // Yalnızca aksiyon gönderimi; pencere bu sürede kapatılamaz.
  const [submitting, setSubmitting] = useState(false);
  // busy yeniden çizimde güncellenir; çift tık/Enter'ı eşzamanlı kilit engeller.
  const sending = useRef(false);
  const [error, setError] = useState<string | null>(null);

  const [packages, reloadPackages] = useApi<{ items: Package[] }>("/api/v1/packages");
  const [settings] = useApi<TransferSettings>("/api/v1/settings/transfer");
  const [preset, setPreset] = useState(() => (baseline ? null : splitIds(params.get("machines")).join(",")));
  const [presetResult, setPresetResult] = useState<{ preset: string; status: "ok" | "error" } | null>(null);
  const presetStatus = !preset ? "ok" : presetResult?.preset === preset ? presetResult.status : "loading";
  useEffect(() => {
    if (!preset) return;
    let cancelled = false;
    const ids = new Set(splitIds(preset));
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
  // Karışık platformda tek bir kabuk seçilemez; komut sessizce başka kabukla gitmesin.
  const mixedShell = kind === "run_command" && platforms.size > 1;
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

  // Bekleyen hazır paket yanıtı, sonradan yapılan tür/paket seçimini ezmesin.
  const pickRun = useRef(0);

  // Bu sunucu sürümünün ajan paketi, dosya yüklemeden kütüphaneye eklenir ve seçilir.
  async function pickBundledAgent(platform: "windows" | "darwin") {
    const run = ++pickRun.current;
    setBusy(true);
    setError(null);
    try {
      const p = await api<Package>("/api/v1/agent-installers/library", {
        method: "POST",
        body: { platform },
      });
      reloadPackages();
      if (run === pickRun.current) setPackageId(p.id);
    } catch (err) {
      if (run === pickRun.current)
        setError(err instanceof Error && err.message ? err.message : t("errors.unknown"));
    } finally {
      setBusy(false);
    }
  }

  // Küçültülmüşken paket kütüphanesi değişmiş olabilir.
  const wasHidden = useRef(false);
  useEffect(() => {
    if (!visible) wasHidden.current = true;
    else if (wasHidden.current) {
      wasHidden.current = false;
      reloadPackages();
    }
  }, [visible, reloadPackages]);

  const ids = useId();
  const [tab, setTab] = useState<Tab>("content");
  const expiresHours = expires || (settings.status === "ok" ? settings.data.default_expiry_hours : 0);
  const tabs: Tab[] = [
    "content",
    "target",
    "schedule",
    ...(kind === "deploy_package" || kind === "bundle" ? (["notify"] as const) : []),
    ...(kind === "bundle" ? (["restart"] as const) : []),
    "summary",
  ];
  const activeTab = tabs.includes(tab) ? tab : "content";
  // Makine listesi ilk kez Hedef sekmesi açılınca yüklenir; sonra filtreleriyle birlikte bağlı kalır.
  const [targetSeen, setTargetSeen] = useState(false);
  if (activeTab === "target" && !targetSeen) setTargetSeen(true);
  // Toplu seçim kısıtı: paketin platformu; pakette tüm paket adımları aynı platformdaysa o platform.
  const stepPlatforms = new Set(
    kind === "bundle"
      ? rows.flatMap(({ step }) =>
          step.kind === "deploy_package"
            ? packageOptions.filter((p) => p.id === step.package_id).map((p) => p.platform)
            : [],
        )
      : usesPackage && pkg
        ? [pkg.platform]
        : [],
  );
  const targetPlatform = stepPlatforms.size === 1 ? [...stepPlatforms][0] : "";
  // Toplu pakette her paket adımının platformu tüm hedeflerle uyuşmalı.
  const mismatch = targets.some((m) => [...stepPlatforms].some((p) => m.os_platform !== p));
  // Dar ekranda seçili sekme kaydırılmış şeridin dışında kalmasın.
  useEffect(() => {
    if (visible) document.getElementById(`${ids}-tab-${activeTab}`)?.scrollIntoView?.({ block: "nearest" });
  }, [ids, activeTab, visible]);
  const hasTargets = targets.length > 0 || groupIds.length > 0 || allMachines;
  const groupName = (id: string) =>
    groups.status === "ok" ? (groups.data.items.find((g) => g.id === id)?.name ?? id) : id;
  const within = (v: number, min: number, max: number) => Number.isInteger(v) && v >= min && v <= max;

  const problems: Problem[] = [];
  const add = (where: Tab, key: string, options?: Record<string, unknown>) =>
    problems.push({ tab: where, text: t(`window.problem.${key}`, options ?? {}) });
  if (!allowed) add("content", "permission");
  if (kind === "bundle") {
    if (!bundleName.trim()) add("content", "bundleName");
    if (!rows.length) add("content", "steps");
    rows.forEach(({ step }, i) => {
      if (
        (step.kind === "deploy_package" && !packageOptions.some((p) => p.id === step.package_id)) ||
        (step.kind === "run_command" && !step.command.trim()) ||
        (step.kind === "deploy_patch" && (!step.patches.length || step.patches.some((id) => !id)))
      )
        add("content", "step", { n: i + 1 });
      const issue = step.prompt && promptProblem(step.prompt, expiresHours);
      if (issue)
        add(step.kind === "restart" ? "restart" : "notify", "prompt", {
          n: i + 1,
          problem: t(`prompt.problem.${issue}`, { hours: expiresHours }),
        });
    });
  } else {
    if (usesPackage && !packageId) add("content", "package");
    if (!usesPackage && !command.trim()) add("content", "command");
    const issue = kind === "deploy_package" && prompt && promptProblem(prompt, expiresHours);
    if (issue) problems.push({ tab: "notify", text: t(`prompt.problem.${issue}`, { hours: expiresHours }) });
  }
  // Varsayılan geçerlilik bilinmeden süre çakışması denetlenemez.
  if (interactive && !expiresHours) add("schedule", "settings");
  if (presetStatus === "loading" || selecting) add("target", "loading");
  else if (presetStatus === "error") add("target", "preset");
  else if (!hasTargets) add("target", "targets");
  if (mismatch) add("target", "mismatch");
  if (mixedShell) add("target", "mixedShell");
  if (!within(timeout, 30, 86400)) add("schedule", "timeout");
  if (bandwidth !== 0 && !(bandwidth >= 64)) add("schedule", "bandwidth");
  if (expires !== 0 && !within(expires, 1, 720)) add("schedule", "expires");
  if (!interactive && retryCount !== 0 && !within(retryCount, 0, 5)) add("schedule", "retry");
  else if (!interactive && retryCount > 0 && !within(retryDelay, 1, 1440)) add("schedule", "retryDelay");

  const packageName = pkg ? `${pkg.name} ${pkg.version}` : "";
  const title =
    (kind === "bundle" ? bundleName.trim() : name.trim()) ||
    (usesPackage && packageName) ||
    t(`actions.kind.${kind}`);
  const detail = allMachines
    ? t("actions.wizard.allMachines")
    : t("window.targets", { machines: targets.length, groups: groupIds.length });

  const signature = JSON.stringify([
    kind,
    rows.map((r) => r.step),
    prompt,
    bundleName,
    packageId,
    shell,
    command,
    name,
    timeout,
    bandwidth,
    expires,
    presetStatus === "ok" ? targets.map((m) => m.id).sort() : splitIds(preset).sort(),
    [...groupIds].sort(),
    allMachines,
    respectWindows,
    startAt,
    retryCount,
    retryDelay,
    rolloutPreset,
  ]);
  const [pristine] = useState(signature);
  const dirty = signature !== pristine;
  useEffect(
    () => onMeta({ title, detail, dirty, sending: submitting }),
    [onMeta, title, detail, dirty, submitting],
  );

  const targetNames = () => [
    ...targets.slice(0, SHOWN_TARGETS).map((m) => m.hostname),
    ...(targets.length > SHOWN_TARGETS ? [t("machineList.more", { n: targets.length - SHOWN_TARGETS })] : []),
    ...groupIds.map(groupName),
  ];

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (sending.current || busy || problems.length) return;
    if (kind === "bundle") {
      const scope = allMachines ? t("actions.wizard.allMachines") : targetNames().join(", ");
      if (!scope || !window.confirm(t("bundle.confirm", { name: bundleName, steps: rows.length, scope })))
        return;
    }
    if (kind === "bundle" && rows.some((r) => r.step.prompt?.force) && !window.confirm(t("prompt.force")))
      return;
    sending.current = true;
    setSubmitting(true);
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
      onDone(a.id);
    } catch (err) {
      const invalid = err instanceof Error && "code" in err && err.code === "request.invalid";
      setError(invalid ? err.message : t(errorKey(err), { defaultValue: t("errors.unknown") }));
      sending.current = false;
      setSubmitting(false);
      setBusy(false);
    }
  }

  function tabKeys(e: KeyboardEvent<HTMLDivElement>) {
    // Adım menüsü geniş ekranda dikey olduğundan yukarı/aşağı okları da çalışır.
    const forward = e.key === "ArrowRight" || e.key === "ArrowDown";
    const step = forward ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (!step) return;
    e.preventDefault();
    const next = tabs[(tabs.indexOf(activeTab) + step + tabs.length) % tabs.length]!;
    setTab(next);
    document.getElementById(`${ids}-tab-${next}`)?.focus();
  }
  const panel = (key: Tab) => ({
    role: "tabpanel",
    id: `${ids}-panel-${key}`,
    "aria-labelledby": `${ids}-tab-${key}`,
    hidden: activeTab !== key,
    className: "stack",
  });
  const promptRows = (restart: boolean) =>
    rows.flatMap(({ id, step }, i) => {
      if (restart ? step.kind !== "restart" : step.kind !== "notice" && step.kind !== "deploy_package")
        return [];
      const set = (next?: Prompt) =>
        setRows((current) =>
          current.map((r) => (r.id === id ? { id, step: { ...r.step, prompt: next } as typeof r.step } : r)),
        );
      return [
        <section className="card card-body stack" key={id}>
          <h3>
            {i + 1}. {t(`actions.kind.${step.kind}`)}
            {step.kind === "deploy_package" &&
              ` · ${packageOptions.find((p) => p.id === step.package_id)?.name ?? ""}`}
          </h3>
          {step.kind === "deploy_package" ? (
            <PackagePrompt value={step.prompt} edit={set} expiresHours={expiresHours} />
          ) : (
            <PromptFields value={step.prompt!} edit={set} expiresHours={expiresHours} />
          )}
        </section>,
      ];
    });
  const contentSummary =
    kind === "bundle"
      ? rows.map((r, i) => `${i + 1}. ${t(`actions.kind.${r.step.kind}`)}`).join(", ")
      : usesPackage
        ? packageName
        : command;
  const notices = (restart: boolean) =>
    (kind === "bundle"
      ? rows.filter((r) => (r.step.kind === "restart") === restart).map((r) => r.step.prompt)
      : [kind === "deploy_package" && !restart ? prompt : undefined]
    )
      .filter((p): p is Prompt => !!p)
      .map((p) => p.message || "—")
      .join(" · ") || t("window.off");

  return (
    <form className="aw-form" noValidate onSubmit={(e) => void submit(e)}>
      <div className="aw-tabs" role="tablist" aria-label={t("actions.wizard.title")} onKeyDown={tabKeys}>
        {tabs.map((key) => (
          <button
            key={key}
            type="button"
            role="tab"
            id={`${ids}-tab-${key}`}
            aria-controls={`${ids}-panel-${key}`}
            aria-selected={activeTab === key}
            tabIndex={activeTab === key ? 0 : -1}
            onClick={() => setTab(key)}
          >
            {t(`window.tab.${key}`)}
            {problems.some((p) => p.tab === key) && (
              <span className="aw-mark" role="img" aria-label={t("window.incomplete")}>
                !
              </span>
            )}
          </button>
        ))}
      </div>
      <div className="aw-body stack">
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
                setPreset(null);
                setTargets([]);
                setTab("target");
              }}
            >
              {t("actions.wizard.resetTargets")}
            </button>
          </div>
        )}
        <div {...panel("content")}>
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
                    name={`${ids}-kind`}
                    value={k}
                    checked={kind === k}
                    disabled={!ok}
                    onChange={() => {
                      pickRun.current++;
                      setKind(k);
                      setPackageId("");
                      // Önceki türün bildirimi/yinelemesi fark edilmeden gönderilmesin.
                      setPrompt(undefined);
                      setRetryCount(0);
                      setRetryDelay(30);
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
                  onChange={(e) => {
                    pickRun.current++;
                    setPackageId(e.target.value);
                  }}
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
              {mixedShell && (
                <div className="alert alert-danger">{t("actions.wizard.mixedPlatformShell")}</div>
              )}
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
        <div {...panel("target")}>
          <h3>{t("actions.wizard.targets", { count: targets.length })}</h3>
          {presetStatus === "loading" ? (
            <p className="muted">{t("common.loading")}</p>
          ) : (
            targetSeen && (
              <MachineTargetList
                selected={targets}
                onChange={setTargets}
                groups={groups.status === "ok" ? groups.data.items : []}
                platform={targetPlatform}
                onBusy={setSelecting}
              />
            )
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
              {t("actions.wizard.platformMismatch", {
                platform: [...stepPlatforms].map((p) => t(`machines.platform.${p}`)).join(" + "),
              })}
            </div>
          )}
          {mixedShell && <div className="alert alert-danger">{t("actions.wizard.mixedPlatformShell")}</div>}
          {targets.length === 0 ? (
            <p className="muted small">{t("actions.wizard.noTargets")}</p>
          ) : (
            <ul className="list-rows">
              {targets.slice(0, SHOWN_TARGETS).map((m) => (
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
              {targets.length > SHOWN_TARGETS && (
                <li className="muted">{t("machineList.more", { n: targets.length - SHOWN_TARGETS })}</li>
              )}
            </ul>
          )}
        </div>
        <div {...panel("schedule")}>
          <div className="form-grid">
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
            <NumberField
              label={t("actions.wizard.timeout")}
              min={30}
              max={86400}
              step={60}
              presets={[900, 3600, 14400]}
              value={timeout}
              onChange={setTimeoutSec}
            />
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
                  value={interactive ? 0 : Number.isNaN(retryCount) ? "" : retryCount}
                  onChange={(e) => setRetryCount(e.target.value === "" ? NaN : Number(e.target.value))}
                />
                <input
                  className="input input-sm"
                  type="number"
                  min={1}
                  max={1440}
                  aria-label={t("actions.wizard.retryDelay")}
                  disabled={interactive || !(retryCount > 0)}
                  value={Number.isNaN(retryDelay) ? "" : retryDelay}
                  onChange={(e) => setRetryDelay(e.target.value === "" ? NaN : Number(e.target.value))}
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
        {tabs.includes("notify") && (
          <div {...panel("notify")}>
            {kind === "deploy_package" ? (
              <PackagePrompt value={prompt} edit={setPrompt} expiresHours={expiresHours} />
            ) : promptRows(false).length ? (
              promptRows(false)
            ) : (
              <p className="muted">{t("window.noNotifySteps")}</p>
            )}
          </div>
        )}
        {tabs.includes("restart") && (
          <div {...panel("restart")}>
            {promptRows(true)}
            {!promptRows(true).length && <p className="muted">{t("window.noRestartSteps")}</p>}
            {can("actions.deploy_patch") && (
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                disabled={busy || rows.length >= 20}
                onClick={() => {
                  const row = { id: crypto.randomUUID(), step: restartStep() };
                  setRows((current) => (current.length < 20 ? [...current, row] : current));
                }}
              >
                {t("window.addRestart")}
              </button>
            )}
          </div>
        )}
        <div {...panel("summary")}>
          {activeTab === "summary" && (
            <dl className="aw-summary">
              <dt>{t("actions.wizard.kind")}</dt>
              <dd>{t(`actions.kind.${kind}`)}</dd>
              <dt>{t("window.tab.content")}</dt>
              <dd>{contentSummary || "—"}</dd>
              {kind === "run_command" && (
                <>
                  <dt>{t("actions.wizard.shell")}</dt>
                  <dd>{mixedShell ? "—" : effectiveShell}</dd>
                </>
              )}
              <dt>{t("window.tab.target")}</dt>
              <dd>{allMachines ? t("actions.wizard.allMachines") : targetNames().join(", ") || "—"}</dd>
              <dt>{t("window.tab.schedule")}</dt>
              <dd>
                {[
                  `${t("actions.wizard.timeout")}: ${Number.isNaN(timeout) ? "—" : timeout}`,
                  expiresHours ? `${t("actions.wizard.expires")}: ${expiresHours}` : "",
                  startAt ? `${t("actions.wizard.startAt")}: ${startAt.replace("T", " ")}` : "",
                  rolloutPreset !== "none" ? t(`actions.rolloutPreset.${rolloutPreset}`) : "",
                  respectWindows ? t("actions.wizard.respectWindows") : "",
                  !interactive && retryCount > 0
                    ? `${t("actions.wizard.retry")}: ${retryCount} / ${retryDelay}`
                    : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </dd>
              {tabs.includes("notify") && (
                <>
                  <dt>{t("window.tab.notify")}</dt>
                  <dd>{notices(false)}</dd>
                </>
              )}
              {tabs.includes("restart") && (
                <>
                  <dt>{t("window.tab.restart")}</dt>
                  <dd>{notices(true)}</dd>
                </>
              )}
            </dl>
          )}
        </div>
      </div>
      <footer className="aw-footer">
        <div className="aw-missing" role="status">
          {problems.length === 0 ? (
            <span className="muted small">{t("window.ready")}</span>
          ) : (
            <>
              <span className="small strong">{t("window.missing")}</span>
              {problems.map((p) => (
                <button key={p.tab + p.text} type="button" onClick={() => setTab(p.tab)}>
                  {t(`window.tab.${p.tab}`)}: {p.text}
                </button>
              ))}
            </>
          )}
        </div>
        <button type="submit" className="btn btn-primary" disabled={busy || problems.length > 0}>
          {busy ? t("actions.wizard.submitting") : t("window.send")}
        </button>
      </footer>
    </form>
  );
}
