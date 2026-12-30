import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useAuth } from "../auth/AuthProvider";
import { useApi } from "../api/useApi";
import type { Package } from "../api/client";
import { BerAI } from "./BerAI";

import { safePrompt, type Prompt } from "./prompt";
import { PackagePrompt, PromptFields } from "./PromptFields";
type Step = { continue_on_error?: boolean; prompt?: Prompt } & (
  | { kind: "restart" | "notice"; prompt: Prompt }
  | { kind: "deploy_package"; package_id: string }
  | { kind: "deploy_patch"; patches: string[] }
  | { kind: "run_command"; shell: "cmd" | "powershell"; command: string }
);
export type BundleRow = { id: string; step: Step };
type Patch = { update_id: string; kb: string; title: string; platform: string };
export function BundleEditor({
  rows,
  setRows,
  packages,
  name,
  setName,
  busy,
  approval,
}: {
  rows: BundleRow[];
  setRows: (r: BundleRow[]) => void;
  packages: Package[];
  name: string;
  setName: (n: string) => void;
  busy: boolean;
  approval: boolean;
}) {
  const { t } = useTranslation();
  const { can } = useAuth();
  const pkg = can("actions.deploy_package"),
    patch = can("actions.deploy_patch"),
    cmd = can("actions.run_command");
  const [data] = useApi<{ items: Patch[] }>(patch ? "/api/v1/patches?" : null);
  const patches = data.status === "ok" ? data.data.items : [];
  const [error, setError] = useState(false);
  const [pending, setPending] = useState<{ name: string; steps: Step[] } | null>(null);
  function append(steps: Step[]) {
    if (rows.length + steps.length <= 20)
      setRows([...rows, ...steps.map((step) => ({ id: crypto.randomUUID(), step }))]);
  }
  function move(i: number, j: number) {
    const copy = rows.slice();
    copy.splice(j, 0, ...copy.splice(i, 1));
    setRows(copy);
  }
  function save() {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(
      new Blob([JSON.stringify({ name, steps: rows.map((r) => r.step) }, null, 2)], {
        type: "application/json",
      }),
    );
    a.download = name.trim().replace(/[^\p{L}\p{N}_.-]/gu, "_") + ".json";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
  async function load(file: File) {
    setPending(null);
    setError(false);
    try {
      if (file.size > 4500000) throw Error();
      const obj = JSON.parse(await file.text());
      if (
        typeof obj.name !== "string" ||
        !obj.name.trim() ||
        obj.name.length > 120 ||
        !Array.isArray(obj.steps) ||
        !obj.steps.length ||
        obj.steps.length > 20
      )
        throw Error();
      const steps = obj.steps.map((s: Step): Step => {
        const policy = {
          continue_on_error: s.continue_on_error === true,
          prompt: s.prompt === undefined ? undefined : safePrompt(s.kind, s.prompt),
        };
        if (
          policy.prompt &&
          ((s.kind === "notice" && can("machines.manage")) || (s.kind === "restart" && patch))
        )
          return { ...policy, kind: s.kind, prompt: policy.prompt };
        if (pkg && s.kind === "deploy_package" && packages.some((p) => p.id === s.package_id))
          return { ...policy, kind: s.kind, package_id: s.package_id };
        if (
          patch &&
          s.kind === "deploy_patch" &&
          Array.isArray(s.patches) &&
          s.patches.length > 0 &&
          s.patches.every((id: string) => patches.some((p) => p.update_id === id))
        )
          return { ...policy, kind: s.kind, patches: [...s.patches] };
        if (
          cmd &&
          s.kind === "run_command" &&
          (s.shell === "cmd" || s.shell === "powershell") &&
          typeof s.command === "string" &&
          s.command.trim() &&
          s.command.length <= 32768
        )
          return { ...policy, kind: s.kind, shell: s.shell, command: s.command };
        throw Error();
      });
      setPending({ name: obj.name, steps });
    } catch {
      setError(true);
    }
  }
  return (
    <fieldset disabled={busy} className="stack" style={{ minWidth: 0, border: 0, padding: 0 }}>
      <label>
        {t("bundle.name")}
        <input
          className="input"
          value={name}
          maxLength={120}
          required
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <div className="report-actions">
        {can("machines.manage") && (
          <button
            className="btn btn-ghost"
            type="button"
            disabled={rows.length >= 20}
            onClick={() => append([{ kind: "notice", prompt: { operation: "notice", message: "" } }])}
          >
            + {t("actions.kind.notice")}
          </button>
        )}
        {patch && (
          <button
            className="btn btn-ghost"
            type="button"
            disabled={rows.length >= 20}
            onClick={() =>
              append([
                {
                  kind: "restart",
                  prompt: {
                    operation: "restart",
                    seconds: 300,
                    deferrals: 1,
                    defer_minutes: 15,
                    message: "",
                  },
                },
              ])
            }
          >
            + {t("actions.kind.restart")}
          </button>
        )}
        {pkg && (
          <button
            className="btn btn-ghost"
            type="button"
            disabled={rows.length >= 20}
            onClick={() => append([{ kind: "deploy_package", package_id: "" }])}
          >
            + {t("actions.kind.deploy_package")}
          </button>
        )}
        {patch && (
          <button
            className="btn btn-ghost"
            type="button"
            disabled={rows.length >= 20}
            onClick={() => append([{ kind: "deploy_patch", patches: [""] }])}
          >
            + {t("actions.kind.deploy_patch")}
          </button>
        )}
        {cmd &&
          (["cmd", "powershell"] as const).map((shell) => (
            <button
              className="btn btn-ghost"
              type="button"
              key={shell}
              disabled={rows.length >= 20}
              onClick={() => append([{ kind: "run_command", shell, command: "" }])}
            >
              + {shell === "cmd" ? "CMD" : "PowerShell"}
            </button>
          ))}
      </div>
      {approval && rows.some((r) => r.step.kind === "run_command") && (
        <div className="alert alert-info">{t("actions.wizard.approvalNote")}</div>
      )}
      {rows.map(({ id, step: s }, i) => {
        const edit = (step: Step) => setRows(rows.map((r) => (r.id === id ? { id, step } : r)));
        return (
          <div className="card card-body stack" key={id}>
            <div className="report-actions">
              <strong>
                {i + 1}. {t(`actions.kind.${s.kind}`)}
              </strong>
              <button
                className="btn btn-ghost"
                type="button"
                aria-label={t("bundle.up")}
                disabled={!i}
                onClick={() => move(i, i - 1)}
              >
                ↑
              </button>
              <button
                className="btn btn-ghost"
                type="button"
                aria-label={t("bundle.down")}
                disabled={i === rows.length - 1}
                onClick={() => move(i, i + 1)}
              >
                ↓
              </button>
              <button
                className="btn btn-ghost"
                type="button"
                onClick={() => setRows(rows.filter((r) => r.id !== id))}
              >
                {t("actions.wizard.remove")}
              </button>
            </div>
            {s.kind === "deploy_package" ? (
              <select
                className="select"
                required
                aria-label={t("actions.wizard.package")}
                value={s.package_id}
                onChange={(e) => edit({ ...s, package_id: e.target.value })}
              >
                <option value="">{t("actions.wizard.pickPackage")}</option>
                {packages.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} {p.version} ({p.platform})
                  </option>
                ))}
              </select>
            ) : s.kind === "deploy_patch" ? (
              <select
                className="select"
                required
                aria-label={t("actions.kind.deploy_patch")}
                multiple
                value={s.patches}
                onChange={(e) =>
                  edit({ ...s, patches: Array.from(e.target.selectedOptions, (o) => o.value) })
                }
              >
                {s.patches
                  .filter((id) => id && !patches.some((p) => p.update_id === id))
                  .map((id) => (
                    <option key={id} value={id}>
                      {id}
                    </option>
                  ))}
                {patches.map((p) => (
                  <option key={p.update_id} value={p.update_id}>
                    {p.kb} {p.title} ({p.platform})
                  </option>
                ))}
              </select>
            ) : s.kind !== "run_command" ? (
              <PromptFields value={s.prompt} edit={(prompt) => edit({ ...s, prompt })} />
            ) : (
              <>
                <label>
                  {s.shell === "cmd" ? "CMD" : "PowerShell"}
                  <textarea
                    className="textarea"
                    required
                    maxLength={32768}
                    value={s.command}
                    onChange={(e) => edit({ ...s, command: e.target.value })}
                  />
                </label>
                {can("machines.read") && (
                  <BerAI
                    shell={s.shell}
                    onApply={(command) => {
                      if (!s.command.trim() || window.confirm(t("ai.replace"))) edit({ ...s, command });
                    }}
                  />
                )}
              </>
            )}
            {s.kind === "deploy_package" && (
              <PackagePrompt value={s.prompt} edit={(prompt) => edit({ ...s, prompt })} />
            )}
            <label className="check">
              <input
                className="checkbox"
                type="checkbox"
                checked={!!s.continue_on_error}
                onChange={(e) => edit({ ...s, continue_on_error: e.target.checked })}
              />
              {t("bundle.continue")}
            </label>
          </div>
        );
      })}
      <p className="hint">{t("bundle.hint")}</p>
      <div className="report-actions">
        <button
          className="btn btn-ghost"
          type="button"
          disabled={
            !rows.length ||
            !name.trim() ||
            rows.some(({ step: s }) =>
              s.kind === "deploy_package"
                ? !s.package_id
                : s.kind === "deploy_patch"
                  ? !s.patches[0]
                  : s.kind === "run_command"
                    ? !s.command.trim()
                    : !s.prompt.message.trim(),
            )
          }
          onClick={save}
        >
          {t("bundle.save")}
        </button>
        <label>
          {t("bundle.load")}
          <input
            type="file"
            accept=".json"
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (f) void load(f);
            }}
          />
        </label>
      </div>
      {error && <p role="alert">{t("bundle.error")}</p>}
      {pending && (
        <button
          className="btn btn-ghost"
          type="button"
          disabled={pending.steps.length + rows.length > 20}
          onClick={() => {
            if (!rows.length) setName(pending.name);
            append(pending.steps);
            setPending(null);
          }}
        >
          {t("bundle.append")}: {pending.name} ({pending.steps.length})
        </button>
      )}
    </fieldset>
  );
}
