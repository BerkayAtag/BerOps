import type {
  ColumnDef,
  PaginationState,
  RowSelectionState,
  SortingState,
  Updater,
} from "@tanstack/react-table";
import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorKey, type MachineListItem, type Page } from "../api/client";
import { useApi } from "../api/useApi";
import { formatRelative } from "../format";
import { DataTable } from "./DataTable";
import type { Target } from "./MachinePicker";
import type { Features } from "./tableFeatures";
import "./MachineTargetList.css";

/** "Tümünü seç" ile alınabilecek en fazla makine sayısı. */
export const MAX_TARGETS = 10000;

type Facet = { value: string; count: number };
type Facets = Partial<Record<"os" | "manufacturers" | "models" | "tags", Facet[]>>;
type Filters = Partial<
  Record<
    "online" | "logged_in" | "reboot_pending" | "os" | "manufacturer" | "model" | "tag" | "group_id" | "seen",
    string
  >
>;
type Bulk = { status: "loading" | "error" | "limit" } | { status: "done"; skipped: number } | null;

const CHIPS = [
  ["online", "online", "true"],
  ["offline", "online", "false"],
  ["loggedIn", "logged_in", "true"],
  ["loggedOut", "logged_in", "false"],
  ["rebootPending", "reboot_pending", "true"],
  ["seenDay", "seen", "w1440"],
] as const;
/** w: son N dakikada görülen, n: N dakikadır görülmeyen. */
const SEEN = ["w60", "w1440", "w10080", "n1440", "n10080", "n43200"] as const;

const toTarget = ({ id, hostname, os_platform }: MachineListItem): Target => ({ id, hostname, os_platform });

export function MachineTargetList({
  selected,
  onChange,
  groups,
  platform = "",
  onBusy,
}: {
  selected: Target[];
  onChange: (update: (current: Target[]) => Target[]) => void;
  groups: { id: string; name: string }[];
  /** Paket platformu; uymayan makineler seçilemez. */
  platform?: string;
  /** Toplu seçim sürerken gönderim engellenebilsin diye bildirilir. */
  onBusy?: (busy: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const [q, setQ] = useState("");
  const [search, setSearch] = useState("");
  const [filters, setFilters] = useState<Filters>({});
  const [sorting, setSorting] = useState<SortingState>([{ id: "hostname", desc: false }]);
  const [pagination, setPagination] = useState<PaginationState>({ pageIndex: 0, pageSize: 25 });
  const [bulk, setBulk] = useState<Bulk>(null);
  // Artan sıra numarası, süren toplu seçimin sonucunu geçersiz kılar.
  const run = useRef(0);
  // Toplu seçim sürerken seçimden çıkarılanlar geri eklenmez.
  const previous = useRef(selected);
  const removed = useRef(new Set<string>());
  useEffect(() => {
    const now = new Set(selected.map((m) => m.id));
    for (const m of previous.current) if (!now.has(m.id)) removed.current.add(m.id);
    for (const id of now) removed.current.delete(id);
    previous.current = selected;
  }, [selected]);

  useEffect(() => {
    const h = window.setTimeout(() => {
      setSearch(q.trim());
      if (q.trim() !== search) setPagination((p) => ({ ...p, pageIndex: 0 }));
    }, 250);
    return () => window.clearTimeout(h);
  }, [q, search]);

  const query = new URLSearchParams({ status: "active" });
  if (search) query.set("q", search);
  for (const [key, value] of Object.entries(filters)) {
    if (!value) continue;
    if (key === "seen") query.set(value[0] === "w" ? "seen_within" : "not_seen_for", value.slice(1));
    else query.set(key, value);
  }
  const filterKey = query.toString();
  const pageQuery = new URLSearchParams(query);
  pageQuery.set("sort", sorting[0]?.id ?? "hostname");
  if (sorting[0]?.desc) pageQuery.set("desc", "true");
  pageQuery.set("page", String(pagination.pageIndex + 1));
  pageQuery.set("page_size", String(pagination.pageSize));

  const [res, reload] = useApi<Page<MachineListItem>>(`/api/v1/machines?${pageQuery}`);
  const [facetRes] = useApi<Facets>("/api/v1/machines/facets");
  const facets: Facets = facetRes.status === "ok" ? facetRes.data : {};
  const items = useMemo(() => (res.status === "ok" ? res.data.items : []), [res]);
  const total = res.status === "ok" ? res.data.total : 0;
  // Yazılan arama henüz uygulanmadıysa "tümünü seç" eski sonuca göre çalışmasın.
  const pending = q.trim() !== search || res.status !== "ok";

  function cancel() {
    run.current++;
    setBulk(null);
    onBusy?.(false);
  }
  // Filtre veya platform değişince ve bileşen kaldırılınca toplu seçim iptal edilir.
  useEffect(
    () => () => {
      run.current++;
      setBulk(null);
      onBusy?.(false);
    },
    [filterKey, platform, onBusy],
  );

  function setFilter(key: keyof Filters, value: string) {
    cancel();
    setFilters((f) => ({ ...f, [key]: value }));
    setPagination((p) => ({ ...p, pageIndex: 0 }));
  }

  const compatible = (m: { os_platform: string }) => !platform || m.os_platform === platform;
  const selection: RowSelectionState = Object.fromEntries(selected.map((m) => [m.id, true as const]));
  const hidden = selected.filter((s) => !items.some((m) => m.id === s.id)).length;

  function select(updater: Updater<RowSelectionState>) {
    const next = typeof updater === "function" ? updater(selection) : updater;
    onChange((current) => {
      const kept = current.filter((m) => next[m.id]);
      const have = new Set(kept.map((m) => m.id));
      return [...kept, ...items.filter((m) => next[m.id] && !have.has(m.id) && compatible(m)).map(toTarget)];
    });
  }

  async function selectAll() {
    const id = ++run.current;
    removed.current.clear();
    setBulk({ status: "loading" });
    onBusy?.(true);
    const found = new Map<string, Target>();
    let skipped = 0;
    let result: Bulk;
    try {
      let page = 1;
      let count = 0;
      do {
        const data = await api<Page<MachineListItem>>(
          `/api/v1/machines?${filterKey}&sort=hostname&page=${page}&page_size=500`,
        );
        if (run.current !== id) return;
        count = data.total;
        if (count > MAX_TARGETS) break;
        for (const m of data.items) {
          if (compatible(m)) found.set(m.id, toTarget(m));
          else skipped++;
        }
        if (!data.items.length) break;
        page++;
      } while ((page - 1) * 500 < count);
      const union = new Set([...selected.map((m) => m.id), ...found.keys()]);
      if (count > MAX_TARGETS || union.size > MAX_TARGETS) result = { status: "limit" };
      else {
        onChange((current) => {
          const have = new Set(current.map((m) => m.id));
          return [
            ...current,
            ...[...found.values()].filter((m) => !have.has(m.id) && !removed.current.has(m.id)),
          ];
        });
        result = { status: "done", skipped };
      }
    } catch {
      if (run.current !== id) return;
      result = { status: "error" };
    }
    setBulk(result);
    onBusy?.(false);
  }

  const columns: ColumnDef<Features, MachineListItem, unknown>[] = [
    {
      id: "hostname",
      header: t("machineList.name"),
      accessorFn: (m) => m.hostname,
      cell: ({ row: { original: m } }) => (
        <>
          <span className="strong">{m.hostname}</span>
          {!compatible(m) && <small className="muted block">{t("machineList.incompatible")}</small>}
        </>
      ),
    },
    {
      id: "online",
      header: t("machineList.status"),
      enableSorting: false,
      cell: ({ row: { original: m } }) => (
        <span className={`target-state${m.online ? " on" : ""}`}>
          {t(m.online ? "machineList.online" : "machineList.offline")}
        </span>
      ),
    },
    {
      id: "user",
      header: t("machineList.user"),
      accessorFn: (m) => m.logged_in_user,
      cell: ({ row: { original: m } }) =>
        m.logged_in_user ? (
          m.logged_in_user
        ) : (
          <span className="muted">
            {t(m.logged_in_user == null ? "machineList.unknown" : "machineList.nobody")}
          </span>
        ),
    },
    {
      id: "last_seen_at",
      header: t("machineList.lastSeen"),
      accessorFn: (m) => m.last_seen_at,
      cell: ({ row: { original: m } }) => formatRelative(m.last_seen_at, i18n.language),
    },
    {
      id: "model",
      header: t("machineList.model"),
      accessorFn: (m) => m.model,
      cell: ({ row: { original: m } }) => [m.manufacturer, m.model].filter(Boolean).join(" ") || "—",
    },
    {
      id: "os",
      header: t("machineList.os"),
      accessorFn: (m) => m.os_name,
      cell: ({ row: { original: m } }) => `${m.os_name ?? ""} ${m.os_version ?? ""}`.trim() || "—",
    },
    {
      id: "ip",
      header: t("machineList.ip"),
      enableSorting: false,
      cell: ({ row: { original: m } }) => m.ip_addresses?.join(", ") || "—",
    },
  ];

  const dropdown = (key: keyof Filters, label: string, options: [string, string][]) => (
    <label key={key}>
      <span className="muted small">{label}</span>
      <select
        className="select select-sm"
        value={filters[key] ?? ""}
        onChange={(e) => setFilter(key, e.target.value)}
      >
        <option value="">{t("machineList.any")}</option>
        {options.map(([value, text]) => (
          <option key={value} value={value}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
  const facet = (list: Facet[] | undefined): [string, string][] =>
    (list ?? []).map((f) => [f.value, `${f.value} (${f.count})`]);

  return (
    <div className="target-list">
      <input
        className="input"
        type="search"
        placeholder={t("machineList.search")}
        aria-label={t("machineList.search")}
        value={q}
        onChange={(e) => {
          cancel();
          setQ(e.target.value);
        }}
        // Enter aksiyonu yanlışlıkla göndermesin.
        onKeyDown={(e) => e.key === "Enter" && e.preventDefault()}
      />
      <div className="target-chips" role="group" aria-label={t("machineList.quick")}>
        {CHIPS.map(([name, key, value]) => (
          <button
            key={name}
            type="button"
            className="target-chip"
            aria-pressed={filters[key] === value}
            onClick={() => setFilter(key, filters[key] === value ? "" : value)}
          >
            {t(`machineList.chip.${name}`)}
          </button>
        ))}
      </div>
      <div className="target-filters">
        {dropdown("os", t("machineList.os"), facet(facets.os))}
        {dropdown("manufacturer", t("machineList.manufacturer"), facet(facets.manufacturers))}
        {dropdown("model", t("machineList.model"), facet(facets.models))}
        {dropdown("tag", t("machineList.tag"), facet(facets.tags))}
        {dropdown(
          "group_id",
          t("machineList.group"),
          groups.map((g) => [g.id, g.name]),
        )}
        {dropdown(
          "seen",
          t("machineList.lastSeen"),
          SEEN.map((v) => [v, t(`machineList.seen.${v}`)]),
        )}
      </div>
      <div className="target-bar">
        <span role="status">{res.status === "ok" && t("machineList.matching", { total })}</span>
        <button
          type="button"
          className="btn btn-ghost btn-sm"
          disabled={!q && !Object.values(filters).some(Boolean)}
          onClick={() => {
            cancel();
            setQ("");
            setSearch("");
            setFilters({});
            setPagination((p) => ({ ...p, pageIndex: 0 }));
          }}
        >
          {t("machineList.clearFilters")}
        </button>
        <button
          type="button"
          className="btn btn-ghost btn-sm"
          disabled={pending || !total || total > MAX_TARGETS || bulk?.status === "loading"}
          onClick={() => void selectAll()}
        >
          {t("machineList.selectAll", { total })}
        </button>
      </div>
      {total > MAX_TARGETS || bulk?.status === "limit" ? (
        <p className="hint">{t("machineList.limit", { max: MAX_TARGETS })}</p>
      ) : null}
      {bulk?.status === "loading" && (
        <p role="status">
          {t("machineList.selecting")}{" "}
          <button type="button" className="btn btn-ghost btn-sm" onClick={cancel}>
            {t("machineList.cancel")}
          </button>
        </p>
      )}
      {bulk?.status === "error" && (
        <div className="alert alert-danger" role="alert">
          {t("machineList.selectError")}
        </div>
      )}
      {bulk?.status === "done" && bulk.skipped > 0 && (
        <p role="status">{t("machineList.skipped", { n: bulk.skipped })}</p>
      )}
      <div className="target-bar">
        <span className="strong">{t("machineList.selected", { n: selected.length })}</span>
        {res.status === "ok" && hidden > 0 && (
          <span className="muted small">{t("machineList.hidden", { n: hidden })}</span>
        )}
        {selected.length > 0 && (
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            onClick={() => {
              cancel();
              onChange(() => []);
            }}
          >
            {t("machineList.clearSelection")}
          </button>
        )}
      </div>
      {res.status === "error" ? (
        <div className="alert alert-danger" role="alert">
          {t(res.error, { defaultValue: t(errorKey(null)) })}{" "}
          <button type="button" className="btn btn-ghost btn-sm" onClick={reload}>
            {t("machineList.retry")}
          </button>
        </div>
      ) : (
        <DataTable
          label={t("machineList.label")}
          data={items}
          columns={columns}
          getRowId={(m) => m.id}
          rowLabel={(m) => t("machineList.selectRow", { name: m.hostname })}
          canSelect={(m) => compatible(m) || !!selection[m.id]}
          sorting={sorting}
          onSortingChange={(u) => {
            setSorting(u);
            setPagination((p) => ({ ...p, pageIndex: 0 }));
          }}
          pagination={pagination}
          onPaginationChange={setPagination}
          serverTotal={total}
          rowSelection={selection}
          onRowSelectionChange={select}
          loading={res.status === "loading"}
        />
      )}
    </div>
  );
}
