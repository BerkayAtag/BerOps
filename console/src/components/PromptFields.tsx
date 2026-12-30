import { useTranslation } from "react-i18next";
import { useAuth } from "../auth/AuthProvider";
import type { Prompt } from "./prompt";
export function PromptFields({ value: p, edit }: { value: Prompt; edit: (v: Prompt) => void }) {
  const { t } = useTranslation();
  const { can } = useAuth();
  return (
    <fieldset className="stack">
      <legend>{t("prompt.title")}</legend>
      <label>
        {t("prompt.message")}
        <textarea
          className="textarea"
          required
          maxLength={500}
          value={p.message}
          onChange={(e) => edit({ ...p, message: e.target.value })}
        />
      </label>
      {p.operation !== "notice" && (
        <label>
          {t("prompt.seconds")}
          <input
            className="input"
            type="number"
            min={p.operation === "restart" ? 60 : 10}
            max={3600}
            required
            value={p.seconds ?? 0}
            onChange={(e) => edit({ ...p, seconds: Number(e.target.value) })}
          />
        </label>
      )}
      {p.operation === "restart" && (
        <>
          <label>
            {t("prompt.limit")}
            <input
              className="input"
              type="number"
              required
              min={0}
              max={5}
              value={p.deferrals ?? 0}
              onChange={(e) =>
                edit({
                  ...p,
                  deferrals: Number(e.target.value),
                  defer_minutes: Number(e.target.value) ? p.defer_minutes || 15 : 0,
                })
              }
            />
          </label>
          {!!p.deferrals && (
            <label>
              {t("prompt.minutes")}
              <input
                className="input"
                type="number"
                required
                min={1}
                max={240}
                value={p.defer_minutes ?? 0}
                onChange={(e) => edit({ ...p, defer_minutes: Number(e.target.value) })}
              />
            </label>
          )}
          {can("machines.manage") && (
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
      <small>{t("prompt.hint")}</small>
    </fieldset>
  );
}
export function PackagePrompt({ value, edit }: { value?: Prompt; edit: (v?: Prompt) => void }) {
  const { t } = useTranslation();
  return (
    <>
      <label className="check">
        <input
          type="checkbox"
          checked={!!value}
          onChange={(e) =>
            edit(e.target.checked ? { operation: "deploy_package", seconds: 300, message: "" } : undefined)
          }
        />
        {t("prompt.install")}
      </label>
      {value && <PromptFields value={value} edit={edit} />}
    </>
  );
}
