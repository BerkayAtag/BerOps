import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, errorText, type GroupsResponse, type Need, type Policy, type PolicyRules } from "../api/client";
import { useApi } from "../api/useApi";
import { useAuth } from "../auth/AuthProvider";
import { KevBadge, PlatformIcon, RiskBadge, SeverityBadge } from "../components/Badges";
import { BuildPill } from "../components/BuildPill";
import { useActionWindows } from "../components/windowContext";
import { DeployForm } from "../components/DeployForm";
import { formatNumber, formatRelative } from "../format";

const NEW_RULES: PolicyRules = {
  mode: "auto",
  apps: true,
  os_patches: true,
  trigger: "vulnerable",
  min_risk: 40,
  platforms: ["windows", "darwin"],
  group_ids: [],
  exclude: [],
  respect_windows: true,
  pilot_percent: 10,
  pilot_hours: 24,
  min_success_percent: 90,
};

function PolicyForm({ policy, onDone }: { policy: Policy | null; onDone: () => void }) {
  const { t } = useTranslation();
  const [name, setName] = useState(policy?.name ?? "");
  const [enabled, setEnabled] = useState(policy?.enabled ?? false);
  const [r, setRules] = useState<PolicyRules>(policy?.rules ?? NEW_RULES);
  const [groups] = useApi<GroupsResponse>("/api/v1/groups");
  const [error, setError] = useState<string | null>(null);
  const set = <K extends keyof PolicyRules>(k: K, v: PolicyRules[K]) => setRules((x) => ({ ...x, [k]: v }));
  const flip = (list: string[], v: string, on: boolean) => (on ? [...list, v] : list.filter((x) => x !== v));

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await api(`/api/v1/remediation/policies${policy ? `/${policy.id}` : ""}`, {
        method: policy ? "PUT" : "POST",
        body: { name, enabled, rules: r },
      });
      onDone();
    } catch (err) {
      setError(errorText(t, err));
    }
  }

  const check = (label: string, checked: boolean, onChange: (v: boolean) => void) => (
    <label className="filter-check" key={label}>
      <input
        type="checkbox"
        className="checkbox"
        checked={checked}
        onChange={(e) => onChange(e.target.checked)}
      />
      {label}
    </label>
  );
  const number = (label: string, k: "min_risk" | "pilot_percent" | "pilot_hours", max: number) => (
    <label>
      {label}
      <input
        className="input input-sm"
        type="number"
        min={0}
        max={max}
        value={r[k]}
        onChange={(e) => set(k, Number(e.target.value))}
      />
    </label>
  );

  return (
    <form className="card card-body stack" onSubmit={(e) => void submit(e)}>
      <h2>{t(policy ? "remediation.editPolicy" : "remediation.newPolicy")}</h2>
      {error && (
        <div className="alert alert-danger" role="alert">
          {error}
        </div>
      )}
      <div className="form-grid">
        <label>
          {t("remediation.field.name")}
          <input
            className="input input-sm"
            required
            maxLength={100}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label>
          {t("remediation.field.mode")}
          <select
            className="select select-sm"
            value={r.mode}
            onChange={(e) => set("mode", e.target.value as PolicyRules["mode"])}
          >
            <option value="auto">{t("remediation.mode.auto")}</option>
            <option value="approval">{t("remediation.mode.approval")}</option>
          </select>
        </label>
        <label>
          {t("remediation.field.trigger")}
          <select
            className="select select-sm"
            value={r.trigger}
            onChange={(e) => set("trigger", e.target.value as PolicyRules["trigger"])}
          >
            <option value="vulnerable">{t("remediation.trigger.vulnerable")}</option>
            <option value="outdated">{t("remediation.trigger.outdated")}</option>
          </select>
        </label>
        {r.trigger === "vulnerable" && number(t("remediation.field.minRisk"), "min_risk", 100)}
        {number(t("remediation.field.pilotPercent"), "pilot_percent", 99)}
        {r.pilot_percent > 0 && number(t("remediation.field.pilotHours"), "pilot_hours", 168)}
      </div>
      <div className="choice-row">
        {check(t("remediation.field.apps"), r.apps, (v) => set("apps", v))}
        {check(t("remediation.field.osPatches"), r.os_patches, (v) => set("os_patches", v))}
        {check("Windows", r.platforms.includes("windows"), (v) =>
          set("platforms", flip(r.platforms, "windows", v)),
        )}
        {check("macOS", r.platforms.includes("darwin"), (v) =>
          set("platforms", flip(r.platforms, "darwin", v)),
        )}
        {check(t("actions.wizard.respectWindows"), r.respect_windows, (v) => set("respect_windows", v))}
      </div>
      {groups.status === "ok" && groups.data.items.length > 0 && (
        <div>
          <p className="small strong">{t("remediation.field.groups")}</p>
          <div className="choice-row">
            {groups.data.items.map((g) =>
              check(g.name, r.group_ids.includes(g.id), (v) => set("group_ids", flip(r.group_ids, g.id, v))),
            )}
          </div>
          <p className="hint">{t("remediation.field.groupsHint")}</p>
        </div>
      )}
      <label>
        <span className="small strong">{t("remediation.field.exclude")}</span>
        <textarea
          className="textarea mono"
          rows={2}
          value={r.exclude.join("\n")}
          onChange={(e) => set("exclude", e.target.value.split("\n"))}
          onBlur={() =>
            set(
              "exclude",
              r.exclude.map((x) => x.trim()).filter((x) => x),
            )
          }
        />
        <span className="hint">{t("remediation.field.excludeHint")}</span>
      </label>
      {check(t("remediation.field.enabled"), enabled, setEnabled)}
      <div className="report-actions">
        <button type="submit" className="btn btn-primary btn-sm">
          {t("common.save")}
        </button>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

function Policies() {
  const { t, i18n } = useTranslation();
  const { can } = useAuth();
  const manage = can("remediation.manage");
  const [resp, reload] = useApi<{ items: Policy[] }>("/api/v1/remediation/policies");
  const [edit, setEdit] = useState<Policy | "new" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const items = resp.status === "ok" ? resp.data.items : [];

  async function toggle(p: Policy) {
    if (!p.enabled && !window.confirm(t("remediation.confirmEnable", { name: p.name }))) return;
    setError(null);
    try {
      await api(`/api/v1/remediation/policies/${p.id}`, {
        method: "PUT",
        body: { name: p.name, enabled: !p.enabled, rules: p.rules },
      });
      reload();
    } catch (err) {
      setError(errorText(t, err));
    }
  }

  async function remove(p: Policy) {
    if (!window.confirm(t("remediation.confirmDelete", { name: p.name }))) return;
    try {
      await api(`/api/v1/remediation/policies/${p.id}`, { method: "DELETE" });
      reload();
    } catch (err) {
      setError(errorText(t, err));
    }
  }

  if (edit)
    return (
      <PolicyForm
        policy={edit === "new" ? null : edit}
        onDone={() => {
          setEdit(null);
          reload();
        }}
      />
    );
  return (
    <section className="card">
      <div className="card-header card-header-row">
        <h2>{t("remediation.policies")}</h2>
        {manage && (
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => setEdit("new")}>
            {t("remediation.newPolicy")}
          </button>
        )}
      </div>
      {error && (
        <div className="card-body">
          <div className="alert alert-danger" role="alert">
            {error}
          </div>
        </div>
      )}
      <ul className="list-rows">
        {items.length === 0 && resp.status === "ok" && (
          <li className="muted">{t("remediation.noPolicies")}</li>
        )}
        {items.map((p) => (
          <li key={p.id}>
            <span className={`pill ${p.enabled ? "pill-success" : "pill-muted"}`}>
              {t(p.enabled ? "remediation.on" : "remediation.off")}
            </span>
            <span className="grow two-line">
              <span className="strong">{p.name}</span>
              <span className="muted small">
                {t(`remediation.trigger.${p.rules.trigger}`)} · {t(`remediation.mode.${p.rules.mode}`)}
                {p.rules.pilot_percent > 0 &&
                  ` · ${t("remediation.pilot", { percent: p.rules.pilot_percent, hours: p.rules.pilot_hours })}`}
                {p.enabled &&
                  p.last_run_at &&
                  ` · ${formatRelative(p.last_run_at, i18n.language)}: ${p.last_result}`}
              </span>
            </span>
            {manage && (
              <span className="report-actions">
                <button
                  type="button"
                  className={`btn btn-sm ${p.enabled ? "btn-ghost" : "btn-primary"}`}
                  onClick={() => void toggle(p)}
                >
                  {t(p.enabled ? "remediation.turnOff" : "remediation.turnOn")}
                </button>
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => setEdit(p)}>
                  {t("remediation.edit")}
                </button>
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => void remove(p)}>
                  {t("remediation.delete")}
                </button>
              </span>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

const isVulnerable = (n: Need) =>
  n.cves > 0 || (n.kind === "patch" && (n.severity === "Critical" || n.severity === "Important"));

export function RemediationPage() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const { can } = useAuth();
  const [resp, reload] = useApi<{ items: Need[]; vulnerable: number }>("/api/v1/remediation/needs");
  const [onlyVulnerable, setOnlyVulnerable] = useState(true);
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<Need | null>(null);
  const [notice, setNotice] = useState<{ kind: "info" | "danger"; text: string } | null>(null);
  const [limit, setLimit] = useState(50);
  const items = resp.status === "ok" ? resp.data.items : [];
  const needle = q.trim().toLocaleLowerCase();
  const shown = items.filter(
    (n) =>
      (!onlyVulnerable || isVulnerable(n)) &&
      (!needle || `${n.name} ${n.publisher} ${n.kb}`.toLocaleLowerCase().includes(needle)),
  );
  const busy = items.some((n) => n.build?.status === "queued" || n.build?.status === "running");
  useEffect(() => {
    if (!busy) return;
    const h = window.setInterval(reload, 5000);
    return () => window.clearInterval(h);
  }, [busy, reload]);

  const windows = useActionWindows();
  const deployItem = (n: Need) => ({ ...n, id: n.kind === "patch" ? `msu:${n.id}` : n.id });
  function queued(name: string, count: number) {
    setNotice({ kind: "info", text: t("catalog.queued", { name, count }) });
    window.setTimeout(reload, 1000);
  }

  const canFix = (n: Need) =>
    can("packages.upload") &&
    can(n.kind === "patch" ? "actions.deploy_patch" : "actions.deploy_package") &&
    n.machines > 0 &&
    !(n.kind === "patch" && n.platform === "darwin");

  return (
    <div className="page">
      <header className="page-header page-header-row">
        <div>
          <h1>{t("remediation.title")}</h1>
          <p className="muted">{t("remediation.subtitle")}</p>
        </div>
        {can("remediation.manage") && (
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() =>
              void api("/api/v1/remediation/run", { method: "POST" })
                .then(() => {
                  setNotice({ kind: "info", text: t("remediation.runStarted") });
                  window.setTimeout(reload, 2000);
                })
                .catch((err: unknown) => setNotice({ kind: "danger", text: errorText(t, err) }))
            }
          >
            {t("remediation.run")}
          </button>
        )}
      </header>
      {notice && (
        <div className={`alert alert-${notice.kind}`} role="status">
          {notice.text}
        </div>
      )}
      <Policies />
      {resp.status === "error" && (
        <div className="alert alert-danger" role="alert">
          {t(resp.error, { defaultValue: t("errors.unknown") })}
        </div>
      )}
      <section className="card">
        <div className="card-header">
          <h2>
            {t("remediation.needs")}{" "}
            {resp.status === "ok" && (
              <span className="muted small">
                {t("remediation.needsCount", {
                  vulnerable: formatNumber(items.filter(isVulnerable).length, lng),
                  total: formatNumber(items.length, lng),
                })}
              </span>
            )}
          </h2>
        </div>
        <div className="toolbar">
          <input
            className="input input-sm"
            type="search"
            placeholder={t("remediation.search")}
            aria-label={t("remediation.search")}
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <label className="filter-check">
            <input
              type="checkbox"
              className="checkbox"
              checked={onlyVulnerable}
              onChange={(e) => setOnlyVulnerable(e.target.checked)}
            />
            {t("remediation.onlyVulnerable")}
          </label>
        </div>
        {selected && canFix(selected) && (
          <section
            className="card stack"
            ref={(el) => {
              el?.scrollIntoView?.({ block: "nearest" });
            }}
          >
            <h3>{selected.name}</h3>
            <DeployForm
              key={`${selected.kind}-${selected.id}`}
              remediation={selected.kind}
              item={deployItem(selected)}
              onCancel={() => setSelected(null)}
              onDone={(count) => {
                setSelected(null);
                queued(selected.name, count);
              }}
            />
          </section>
        )}
        <div className="table-wrap">
          <table className="table" aria-label={t("remediation.needs")}>
            <thead>
              <tr>
                <th>{t("remediation.col.what")}</th>
                <th>{t("remediation.col.version")}</th>
                <th>{t("remediation.col.risk")}</th>
                <th>{t("remediation.col.machines")}</th>
                <th>{t("remediation.col.status")}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {resp.status === "loading" && (
                <tr>
                  <td colSpan={6} className="muted">
                    {t("common.loading")}
                  </td>
                </tr>
              )}
              {resp.status === "ok" && shown.length === 0 && (
                <tr>
                  <td colSpan={6} className="muted">
                    {t(onlyVulnerable ? "remediation.emptyVulnerable" : "remediation.empty")}
                  </td>
                </tr>
              )}
              {shown.slice(0, limit).map((n) => (
                <tr key={`${n.kind}-${n.id}`}>
                  <td>
                    <span className="cell-host">
                      <PlatformIcon platform={n.platform} />
                      <span className="cell-wrap">
                        <strong>{n.name}</strong>
                        {n.publisher && <span className="muted small block">{n.publisher}</span>}
                      </span>
                    </span>
                  </td>
                  <td className="small version-cell">
                    {n.kind === "app" ? (
                      <>
                        <span className="muted" title={n.versions.join(", ")}>
                          {n.versions.length > 1 ? `${n.versions[0]} – ${n.versions.at(-1)}` : n.versions[0]}
                        </span>{" "}
                        → <strong>{n.latest}</strong>
                      </>
                    ) : (
                      n.kb || "—"
                    )}
                  </td>
                  <td>
                    {n.kind === "patch" ? <SeverityBadge severity={n.severity} /> : null}
                    {n.kind === "app" && n.cves > 0 ? <RiskBadge score={n.max_risk} /> : null}
                    {n.kev && <KevBadge ransomware={false} />}
                    {n.cves > 0 && <span className="muted small block">{n.cves} CVE</span>}
                    {n.kind === "app" && n.cves === 0 && <span className="muted small">—</span>}
                  </td>
                  <td>
                    {formatNumber(n.machines, lng)}
                    {n.user_installs > 0 && (
                      <span className="muted small block" title={t("remediation.userInstallsHint")}>
                        {t("remediation.userInstalls", { count: n.user_installs })}
                      </span>
                    )}
                  </td>
                  <td className="note-cell">
                    {n.build && <BuildPill build={n.build} />}
                    {n.build?.status === "failed" && (
                      <span className="muted small block">{n.build.error}</span>
                    )}
                    {n.hold && (
                      <span className="muted small block">
                        {t(`remediation.hold.${n.hold}`, { defaultValue: n.hold })}
                      </span>
                    )}
                  </td>
                  <td className="action-cell">
                    {canFix(n) && (
                      <button
                        type="button"
                        className="btn btn-primary btn-sm"
                        disabled={!!selected}
                        onClick={() => {
                          setNotice(null);
                          if (windows)
                            windows.openCatalog({
                              item: deployItem(n),
                              remediation: n.kind,
                              onDone: (count) => queued(n.name, count),
                            });
                          else setSelected(n);
                        }}
                      >
                        {t("remediation.fix")}
                      </button>
                    )}
                    {n.kind === "patch" && n.platform === "darwin" && (
                      <Link to="/yamalar" className="small">
                        {t("remediation.viaPatches")}
                      </Link>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {shown.length > limit && (
          <div className="pager">
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setLimit((x) => x + 100)}>
              {t("remediation.more", { count: shown.length - limit })}
            </button>
          </div>
        )}
      </section>
    </div>
  );
}
