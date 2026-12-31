import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorText, type CatalogItem, type GroupsResponse } from "../api/client";
import { useApi } from "../api/useApi";
import { ROLLOUT_PRESETS, type RolloutPreset } from "../rollout";
import type { WindowMeta } from "./windowContext";
import { MachinePicker, type Target } from "./MachinePicker";

type Scope = "machines" | "outdated" | "all";

export function DeployForm({
  item,
  remediation,
  onDone,
  onCancel,
  onMeta,
}: {
  item: Pick<CatalogItem, "id" | "name" | "platform">;
  remediation?: "app" | "patch";
  onDone: (n: number) => void;
  onCancel: () => void;
  onMeta?: (meta: WindowMeta) => void;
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
  const sending = useRef(false);
  const empty = scope === "machines" && targets.length === 0 && groupIds.length === 0;
  const radio = useId();

  const detail =
    scope === "machines"
      ? t("window.targets", { machines: targets.length, groups: groupIds.length })
      : t(`catalog.scope.${scope}`);
  const dirty =
    targets.length > 0 ||
    groupIds.length > 0 ||
    scope !== "machines" ||
    preset !== "none" ||
    windows !== !!remediation;
  useEffect(
    () => onMeta?.({ title: item.name, detail, dirty, sending: busy }),
    [onMeta, item.name, detail, dirty, busy],
  );

  async function submit() {
    if (sending.current || busy || empty) return;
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
    sending.current = true;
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
      sending.current = false;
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
            <input type="radio" name={radio} checked={scope === s} onChange={() => setScope(s)} />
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
