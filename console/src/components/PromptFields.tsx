import { useId } from "react";
import { useTranslation } from "react-i18next";
import { useAuth } from "../auth/AuthProvider";
import { NumberField } from "./NumberField";
import { promptProblem, promptWindow, type Prompt } from "./prompt";

const TEMPLATES = ["a", "b", "c"] as const;

export function PromptFields({
  value: p,
  edit,
  expiresHours = 0,
}: {
  value: Prompt;
  edit: (v: Prompt) => void;
  expiresHours?: number;
}) {
  const { t } = useTranslation();
  const { can } = useAuth();
  const messageId = useId();
  const problem = promptProblem(p, expiresHours);
  const template = (k: string) => t(`prompt.templates.${p.operation}.${k}.text`);
  const duration = (s: number) =>
    s % 3600 === 0
      ? t("window.hours", { n: s / 3600 })
      : s % 60 === 0
        ? t("window.minutes", { n: s / 60 })
        : t("common.seconds", { n: s });
  const total = promptWindow(p);
  return (
    <div className="aw-notify">
      <fieldset className="stack">
        <legend>{t("prompt.title")}</legend>
        <div className="aw-chips" role="group" aria-label={t("prompt.templatesLabel")}>
          {TEMPLATES.map((k) => (
            <button
              key={k}
              type="button"
              className="aw-preset"
              aria-pressed={p.message === template(k)}
              onClick={() => {
                const custom = p.message.trim() && !TEMPLATES.some((x) => template(x) === p.message);
                if (!custom || window.confirm(t("prompt.replace"))) edit({ ...p, message: template(k) });
              }}
            >
              {t(`prompt.templates.${p.operation}.${k}.label`)}
            </button>
          ))}
        </div>
        <div>
          <label htmlFor={messageId}>{t("prompt.message")}</label>
          <textarea
            id={messageId}
            className="textarea aw-message"
            required
            maxLength={500}
            value={p.message}
            onChange={(e) => edit({ ...p, message: e.target.value })}
          />
        </div>
        {p.operation !== "notice" && (
          <NumberField
            label={t("prompt.seconds")}
            min={p.operation === "restart" ? 60 : 10}
            max={3600}
            step={60}
            presets={[60, 300, 900, 1800, 3600]}
            format={duration}
            value={p.seconds ?? NaN}
            onChange={(seconds) => edit({ ...p, seconds })}
          />
        )}
        {p.operation !== "notice" && (
          <>
            <NumberField
              label={t("prompt.limit")}
              min={0}
              max={5}
              presets={[0, 1, 2, 3, 5]}
              value={p.deferrals ?? 0}
              onChange={(deferrals) =>
                edit({
                  ...p,
                  deferrals,
                  defer_minutes: deferrals === 0 ? 0 : p.defer_minutes || 15,
                })
              }
            />
            {(p.deferrals ?? 0) !== 0 && (
              <NumberField
                label={t("prompt.minutes")}
                min={1}
                max={240}
                step={5}
                presets={[15, 30, 60, 120, 240]}
                format={(m) => duration(m * 60)}
                value={p.defer_minutes ?? NaN}
                onChange={(defer_minutes) => edit({ ...p, defer_minutes })}
              />
            )}
            {p.operation === "restart" && can("machines.manage") && (
              <label className="check">
                <input
                  type="checkbox"
                  checked={!!p.force}
                  onChange={(e) => edit({ ...p, force: e.target.checked })}
                />
                {t("prompt.force")}
              </label>
            )}
          </>
        )}
        {p.operation === "deploy_package" && <p className="small">{t("prompt.deferInstallHint")}</p>}
        {(p.operation === "restart" || !!p.deferrals) && !Number.isNaN(total) && (
          <p className="small">
            {t("prompt.total", {
              defer: duration((p.deferrals ?? 0) * (p.defer_minutes ?? 0) * 60),
              total: duration(total),
            })}
          </p>
        )}
        {problem && (
          <p className="aw-problem small">{t(`prompt.problem.${problem}`, { hours: expiresHours })}</p>
        )}
        <small className="hint">{t("prompt.hint")}</small>
      </fieldset>
      <PromptPreview value={p} />
    </div>
  );
}

/** Ajanın Windows penceresinin (installers/windows/agent/Prompt.cs) temsili. */
function PromptPreview({ value: p }: { value: Prompt }) {
  const { t } = useTranslation();
  const left = p.deferrals || 0;
  const seconds = p.seconds || 0;
  const clock = `${String(Math.floor(seconds / 60)).padStart(2, "0")}:${String(seconds % 60).padStart(2, "0")}`;
  return (
    <div className="aw-preview" role="group" aria-label={t("prompt.preview")}>
      <p className="muted small">{t("prompt.preview")}</p>
      <div className="aw-preview-window">
        <div className="aw-preview-brand">BerOps</div>
        <div className="aw-preview-body">
          <strong>{t(`prompt.screen.title.${p.operation}`)}</strong>
          <p className="aw-preview-message">{p.message || t("prompt.screen.empty")}</p>
          {p.operation !== "notice" && (
            <p className="aw-preview-clock">
              {t(
                `prompt.screen.${p.operation === "restart" ? (p.force ? "forced" : "optional") : "install"}`,
              )}
              : {clock}
            </p>
          )}
          {p.operation === "deploy_package" && left > 0 && (
            <p className="muted small">{t("prompt.screen.deferInfo", { minutes: p.defer_minutes || 0 })}</p>
          )}
          <div className="aw-preview-buttons">
            {p.operation === "restart" && left > 0 && (
              <span>{t("prompt.screen.defer", { minutes: p.defer_minutes || 0, left })}</span>
            )}
            {p.operation === "deploy_package" && left > 0 && (
              <span>{t("prompt.screen.deferInstall", { left })}</span>
            )}
            <span className="aw-preview-primary">{t(`prompt.screen.button.${p.operation}`)}</span>
          </div>
        </div>
      </div>
    </div>
  );
}

export function PackagePrompt({
  value,
  edit,
  expiresHours,
}: {
  value?: Prompt;
  edit: (v?: Prompt) => void;
  expiresHours?: number;
}) {
  const { t } = useTranslation();
  return (
    <>
      <label className="check aw-switch">
        <input
          type="checkbox"
          role="switch"
          checked={!!value}
          onChange={(e) =>
            edit(e.target.checked ? { operation: "deploy_package", seconds: 300, message: "" } : undefined)
          }
        />
        {t("prompt.install")}
      </label>
      {value && <PromptFields value={value} edit={edit} expiresHours={expiresHours} />}
    </>
  );
}
