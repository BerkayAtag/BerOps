import { useState, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "../api/client";
import "./BerAI.css";

type Reply = { text: string; draft?: { shell: string; code: string } };
type Props = { shell?: "cmd" | "powershell"; onApply?: (code: string) => void };
export function BerAI({ shell, onApply }: Props) {
  const { t } = useTranslation();
  const dialog = useRef<HTMLDialogElement>(null);
  const [message, setMessage] = useState("");
  const [reply, setReply] = useState<Reply>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const seq = useRef(0);
  const logo = (
    <svg width="30" height="30" viewBox="0 0 32 32" aria-hidden="true">
      <path stroke="var(--ber-primary)" strokeWidth="2" d="M9 1v30M16 1v30M23 1v30M1 9h30M1 16h30M1 23h30" />
      <rect x="4" y="4" width="24" height="24" rx="6" fill="var(--ber-primary)" />
      <text x="16" y="22" fontSize="17" fontWeight="800" textAnchor="middle" fill="var(--ber-on-primary)">
        B
      </text>
    </svg>
  );
  async function ask() {
    if (!message.trim() || busy) return;
    const id = ++seq.current;
    setError(false);
    setBusy(true);
    setReply(undefined);
    try {
      const answer = await api<Reply>("/api/v1/assistant", {
        method: "POST",
        body: { message, mode: shell ? "draft" : "help", shell },
      });
      if (id === seq.current) setReply(answer);
    } catch {
      if (id === seq.current) setError(true);
    } finally {
      if (id === seq.current) setBusy(false);
    }
  }
  return (
    <>
      <button
        className="ai-open"
        type="button"
        aria-label="BerAI"
        aria-haspopup="dialog"
        onClick={() => dialog.current?.showModal()}
      >
        {logo}
        <span>BerAI</span>
      </button>
      {createPortal(
        <dialog
          className="ai-panel"
          ref={dialog}
          aria-label="BerAI"
          onClose={() => {
            seq.current++;
            setBusy(false);
            setReply(undefined);
            setMessage("");
            setError(false);
          }}
        >
          <header>
            {logo}
            <strong>BerAI</strong>
            <button className="btn btn-ghost" type="button" onClick={() => dialog.current?.close()}>
              {t("ai.close")}
            </button>
          </header>
          <p>{shell ? t("ai.review", { shell }) : t("ai.help")}</p>
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              e.stopPropagation();
              void ask();
            }}
          >
            <textarea
              className="input"
              rows={4}
              aria-label={t("ai.ask")}
              disabled={busy}
              maxLength={2000}
              value={message}
              onChange={(e) => {
                setMessage(e.target.value);
                setReply(undefined);
              }}
            />
            <button className="btn btn-primary" disabled={busy || !message.trim()}>
              {busy ? t("common.loading") : t("ai.ask")}
            </button>
          </form>
          {error && <p role="alert">{t("ai.error")}</p>}
          <div aria-live="polite">
            {reply && <p>{reply.text}</p>}
            {reply?.draft && shell && reply.draft.shell === shell && onApply && (
              <>
                <pre>{reply.draft.code}</pre>
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => {
                    onApply(reply.draft!.code);
                    dialog.current?.close();
                  }}
                >
                  {t("ai.apply")}
                </button>
              </>
            )}
          </div>
        </dialog>,
        document.body,
      )}
    </>
  );
}
