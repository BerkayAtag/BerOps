import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { MachineListItem, Page } from "../api/client";
import { useApi } from "../api/useApi";
import { PlatformIcon } from "./Badges";

export type Target = { id: string; hostname: string; os_platform: "windows" | "darwin" };

/** Ada göre arayıp makine seçtirir. platform verilirse yalnızca o platformdaki makineler listelenir. */
export function MachinePicker({
  selected,
  onAdd,
  platform = "",
}: {
  selected: Target[];
  onAdd: (m: Target) => void;
  platform?: string;
}) {
  const { t } = useTranslation();
  const [q, setQ] = useState("");
  const [debounced, setDebounced] = useState("");
  useEffect(() => {
    const h = window.setTimeout(() => setDebounced(q.trim()), 250);
    return () => window.clearTimeout(h);
  }, [q]);
  const [res] = useApi<Page<MachineListItem>>(
    debounced
      ? `/api/v1/machines?${new URLSearchParams({ q: debounced, status: "active", platform, page_size: "20" })}`
      : null,
  );
  const items =
    debounced && res.status === "ok"
      ? res.data.items.filter((m) => !selected.some((s) => s.id === m.id))
      : [];
  return (
    <div>
      <input
        className="input input-sm"
        type="search"
        placeholder={t("actions.wizard.searchMachines")}
        aria-label={t("actions.wizard.searchMachines")}
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {items.length > 0 && (
        <ul className="picker-results">
          {items.map((m) => (
            <li key={m.id}>
              <button type="button" onClick={() => onAdd(m)}>
                <PlatformIcon platform={m.os_platform} />
                <span className="strong">{m.hostname}</span>
                <span className="muted small">{m.os_name}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
