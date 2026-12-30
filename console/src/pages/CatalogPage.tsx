import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, errorText, type CatalogItem, type CatalogStatus, type Page } from "../api/client";
import { useApi } from "../api/useApi";
import { useAuth } from "../auth/AuthProvider";
import { PlatformIcon } from "../components/Badges";
import { useActionWindows } from "../components/windowContext";
import { BuildPill } from "../components/BuildPill";
import { DeployForm } from "../components/DeployForm";
import { formatDateTime, formatNumber } from "../format";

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
  const windows = useActionWindows();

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

  function queued(name: string, count: number) {
    setNotice({ kind: "info", text: t("catalog.queued", { name, count }) });
    refresh();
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
                      aria-expanded={windows ? undefined : open === e.id}
                      onClick={() =>
                        windows
                          ? windows.openCatalog({ item: e, onDone: (n) => queued(e.name, n) })
                          : setOpen((x) => (x === e.id ? null : e.id))
                      }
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
                    queued(e.name, n);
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
