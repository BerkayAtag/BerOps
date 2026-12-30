import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import {
  api,
  errorText,
  type CatalogItem,
  type CatalogStatus,
  type GroupsResponse,
  type Page,
} from "../api/client";
import { useApi } from "../api/useApi";
import { useAuth } from "../auth/AuthProvider";
import { PlatformIcon } from "../components/Badges";
import { BuildPill } from "../components/BuildPill";
import { MachinePicker, type Target } from "../components/MachinePicker";
import { formatDateTime, formatNumber } from "../format";
import { ROLLOUT_PRESETS, type RolloutPreset } from "../rollout";

type Scope = "machines" | "outdated" | "all";

export function DeployForm({
  item,
  remediation,
  onDone,
  onCancel,
}: {
  item: Pick<CatalogItem, "id" | "name" | "platform">;
  remediation?: "app" | "patch";
  onDone: (n: number) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [scope, setScope] = useState<Scope>("machines");
  const [targets, setTargets] = useState<Target[]>([]);
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [groups] = useApi<GroupsResponse>("/api/v1/groups");
  const [windows, setWindows] = useState(!!remediation);
  const scopes: Scope[] = remediation ? ["machines", "all"] : ["machines", "outdated", "all"];
  const [preset, setPreset] = useState<RolloutPreset>("none");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const empty = scope === "machines" && targets.length === 0 && groupIds.length === 0;

  async function submit() {
    if (busy || empty) return;
    if (
      (remediation || scope === "all") &&
      !window.confirm(
        t(remediation ? "remediation.confirmTargets" : "catalog.confirmAll", {
          name: item.name,
          scope: t(`catalog.scope.${scope}`),
        }),
      )
    )
      return;
    setBusy(true);
    setError(null);
    try {
      const r = await api<{ machines: number }>("/api/v1/catalog/deploy", {
        method: "POST",
        body: {
          id: item.id,
          machine_ids: scope === "machines" ? targets.map((x) => x.id) : [],
          group_ids: scope === "machines" ? groupIds : [],
          all_machines: scope !== "machines",
          update: remediation === "app" || scope === "outdated",
          respect_windows: windows,
          rollout: ROLLOUT_PRESETS[preset] ?? undefined,
        },
      });
      onDone(r.machines);
    } catch (err) {
      setError(errorText(t, err));
      setBusy(false);
    }
  }

  return (
    <div className="stack">
      {error && (
        <div className="alert alert-danger" role="alert">
          {error}
        </div>
      )}
      <div className="choice-row" role="radiogroup" aria-label={t("catalog.target")}>
        {scopes.map((s) => (
          <label key={s} className="filter-check">
            <input type="radio" name="hedef" checked={scope === s} onChange={() => setScope(s)} />
            {t(`catalog.scope.${s}`)}
          </label>
        ))}
      </div>
      {scope === "machines" && (
        <>
          <MachinePicker
            platform={item.platform}
            selected={targets}
            onAdd={(m) => setTargets((l) => [...l, m])}
          />
          {targets.length > 0 && (
            <div className="stage-list">
              {targets.map((m) => (
                <button
                  key={m.id}
                  type="button"
                  className="tag"
                  aria-label={t("catalog.removeTarget", { name: m.hostname })}
                  onClick={() => setTargets((l) => l.filter((x) => x.id !== m.id))}
                >
                  {m.hostname} ×
                </button>
              ))}
            </div>
          )}
          {groups.status === "ok" && groups.data.items.length > 0 && (
            <div className="choice-row">
              {groups.data.items.map((g) => (
                <label key={g.id} className="filter-check">
                  <input
                    type="checkbox"
                    className="checkbox"
                    checked={groupIds.includes(g.id)}
                    onChange={(e) =>
                      setGroupIds((l) => (e.target.checked ? [...l, g.id] : l.filter((x) => x !== g.id)))
                    }
                  />
                  {g.name}
                </label>
              ))}
            </div>
          )}
        </>
      )}
      <div className="form-grid">
        <label>
          {t("actions.wizard.rollout")}
          <select
            className="select select-sm"
            value={preset}
            onChange={(e) => setPreset(e.target.value as RolloutPreset)}
          >
            {(Object.keys(ROLLOUT_PRESETS) as RolloutPreset[]).map((p) => (
              <option key={p} value={p}>
                {t(`actions.rolloutPreset.${p}`)}
              </option>
            ))}
          </select>
        </label>
      </div>
      <label className="filter-check">
        <input
          type="checkbox"
          className="checkbox"
          checked={windows}
          onChange={(e) => setWindows(e.target.checked)}
        />
        {t("actions.wizard.respectWindows")}
      </label>
      <div className="report-actions">
        <button
          type="button"
          className="btn btn-primary btn-sm"
          disabled={busy || empty}
          onClick={() => void submit()}
        >
          {t("catalog.deploy")}
        </button>
        <button type="button" className="btn btn-ghost btn-sm" disabled={busy} onClick={onCancel}>
          {t("common.cancel")}
        </button>
      </div>
    </div>
  );
}

function Activity({ status }: { status: CatalogStatus }) {
  const { t, i18n } = useTranslation();
  const builds = status.builds.filter((b) => b.status !== "ready").slice(0, 8);
  const deploys = status.deploys.slice(0, 8);
  if (builds.length === 0 && deploys.length === 0) return null;
  return (
    <section className="card" aria-live="polite">
      <div className="card-header">
        <h2>{t("catalog.activity")}</h2>
      </div>
      <ul className="list-rows">
        {deploys.map((d) => (
          <li key={d.id}>
            <span className="grow two-line">
              <span className="strong">{d.name}</span>
              <span className="muted small">
                {d.username} · {formatDateTime(d.created_at, i18n.language)}
                {d.error && ` · ${d.error}`}
              </span>
            </span>
            <span
              className={`pill ${d.status === "done" ? "pill-success" : d.status === "failed" ? "pill-danger" : "pill-info"}`}
            >
              {t(`catalog.deployState.${d.status}`)}
            </span>
            {d.action_ids.map((a, i) => (
              <Link key={a} to={`/aksiyonlar/${a}`} className="small">
                {t("catalog.viewAction")}
                {d.action_ids.length > 1 && ` ${i + 1}`}
              </Link>
            ))}
          </li>
        ))}
        {builds.map((b) => (
          <li key={b.id}>
            <span className="grow two-line">
              <span className="strong">
                {b.name} {b.catalog_id.startsWith("msu:") ? "" : b.version}
              </span>
              <span className="muted small">{b.error || b.requested_by}</span>
            </span>
            <BuildPill build={b} />
          </li>
        ))}
      </ul>
    </section>
  );
}

export function CatalogPage() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const { can } = useAuth();
  const [q, setQ] = useState("");
  const [debounced, setDebounced] = useState("");
  const [platform, setPlatform] = useState("");
  const [page, setPage] = useState(1);
  useEffect(() => {
    const h = window.setTimeout(() => {
      setDebounced(q.trim());
      setPage(1);
    }, 250);
    return () => window.clearTimeout(h);
  }, [q]);
  const [list, reloadList] = useApi<Page<CatalogItem>>(
    `/api/v1/catalog?${new URLSearchParams({ q: debounced, platform, page: String(page) })}`,
  );
  const [statusResp, reloadStatus] = useApi<CatalogStatus>("/api/v1/catalog/status");
  const [open, setOpen] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ kind: "info" | "danger"; text: string } | null>(null);
  const status = statusResp.status === "ok" ? statusResp.data : null;
  const canPrepare = can("packages.upload") && (status?.enabled ?? false);
  const canDeploy = canPrepare && can("actions.deploy_package");

  // Hazırlama veya dağıtım sürerken durum kendiliğinden yenilenir.
  const busy =
    status !== null &&
    (status.syncing ||
      status.builds.some((b) => b.status === "queued" || b.status === "running") ||
      status.deploys.some((d) => d.status === "waiting"));
  useEffect(() => {
    if (!busy) return;
    const h = window.setInterval(() => {
      reloadStatus();
      reloadList();
    }, 3000);
    return () => window.clearInterval(h);
  }, [busy, reloadStatus, reloadList]);

  function refresh() {
    reloadStatus();
    reloadList();
  }

  async function prepare(item: CatalogItem) {
    setNotice(null);
    try {
      await api("/api/v1/catalog/prepare", { method: "POST", body: { ids: [item.id] } });
      refresh();
    } catch (err) {
      setNotice({ kind: "danger", text: errorText(t, err) });
    }
  }

  async function sync() {
    setNotice(null);
    try {
      await api("/api/v1/catalog/sync", { method: "POST" });
      setNotice({ kind: "info", text: t("catalog.syncStarted") });
      window.setTimeout(refresh, 1500);
    } catch (err) {
      setNotice({ kind: "danger", text: errorText(t, err) });
    }
  }

  const items = list.status === "ok" ? list.data.items : [];
  const total = list.status === "ok" ? list.data.total : 0;
  const pages = list.status === "ok" ? Math.max(1, Math.ceil(total / list.data.page_size)) : 1;

  return (
    <div className="page">
      <header className="page-header page-header-row">
        <div>
          <h1>{t("catalog.title")}</h1>
          <p className="muted">
            {status
              ? t("catalog.subtitle", {
                  windows: formatNumber(status.counts.windows, lng),
                  macos: formatNumber(status.counts.darwin, lng),
                })
              : t("common.loading")}
          </p>
        </div>
        {can("settings.write") && status?.enabled && (
          <button
            type="button"
            className="btn btn-ghost"
            disabled={status.syncing}
            onClick={() => void sync()}
          >
            {t("catalog.sync")}
          </button>
        )}
      </header>
      {status && !status.enabled && <div className="alert alert-info">{t("catalog.disabled")}</div>}
      {status?.last_error && (
        <div className="alert alert-warning">{t("catalog.syncError", { error: status.last_error })}</div>
      )}
      {notice && (
        <div className={`alert alert-${notice.kind}`} role="status">
          {notice.text}
        </div>
      )}
      {status && <Activity status={status} />}
      {list.status === "error" && (
        <div className="alert alert-danger" role="alert">
          {t(list.error, { defaultValue: t("errors.unknown") })}
        </div>
      )}
      <section className="card">
        <div className="toolbar">
          <input
            className="input input-sm"
            type="search"
            placeholder={t("catalog.search")}
            aria-label={t("catalog.search")}
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <select
            className="select select-sm"
            aria-label={t("patches.platform")}
            value={platform}
            onChange={(e) => {
              setPlatform(e.target.value);
              setPage(1);
            }}
          >
            <option value="">{t("patches.allPlatforms")}</option>
            <option value="windows">Windows</option>
            <option value="darwin">macOS</option>
          </select>
        </div>
        <ul className="catalog-list">
          {list.status === "loading" && items.length === 0 && (
            <li className="muted">{t("common.loading")}</li>
          )}
          {list.status === "ok" && items.length === 0 && <li className="muted">{t("catalog.empty")}</li>}
          {items.map((e) => (
            <li key={e.id}>
              <div className="catalog-row">
                <PlatformIcon platform={e.platform} />
                <div className="grow">
                  <p>
                    <strong>{e.name}</strong> <span className="mono small">{e.version}</span>
                  </p>
                  <p className="muted small">
                    {[e.publisher, e.description].filter(Boolean).join(" · ")}
                    {!e.verified && ` · ${t("catalog.appleVerified")}`}
                  </p>
                </div>
                <div className="report-actions">
                  {e.builds.map((b) => (
                    <BuildPill key={b.id} build={b} />
                  ))}
                  {canPrepare && e.builds.length === 0 && (
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      title={t("catalog.prepareHint")}
                      onClick={() => void prepare(e)}
                    >
                      {t("catalog.prepare")}
                    </button>
                  )}
                  {canDeploy && (
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      aria-expanded={open === e.id}
                      onClick={() => setOpen((x) => (x === e.id ? null : e.id))}
                    >
                      {t("catalog.install")}
                    </button>
                  )}
                </div>
              </div>
              {open === e.id && (
                <DeployForm
                  item={e}
                  onCancel={() => setOpen(null)}
                  onDone={(n) => {
                    setOpen(null);
                    setNotice({ kind: "info", text: t("catalog.queued", { name: e.name, count: n }) });
                    refresh();
                  }}
                />
              )}
            </li>
          ))}
        </ul>
        {pages > 1 && (
          <div className="pager">
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              disabled={page <= 1}
              onClick={() => setPage((p) => p - 1)}
            >
              ←
            </button>
            <span className="muted small">
              {formatNumber(page, lng)} / {formatNumber(pages, lng)}
            </span>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              disabled={page >= pages}
              onClick={() => setPage((p) => p + 1)}
            >
              →
            </button>
          </div>
        )}
      </section>
      {status && (
        <p className="muted small">
          {t("catalog.source", { time: formatDateTime(status.generated, lng) })}{" "}
          <Link to="/paketler">{t("catalog.uploadOwn")}</Link>
        </p>
      )}
    </div>
  );
}
