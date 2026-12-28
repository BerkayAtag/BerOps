import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useParams } from "react-router";
import {
  api,
  ApiError,
  errorText,
  type MachineDetail,
  type RemoteStatus,
  type Shell,
  type TerminalOutput,
  type TerminalSession,
} from "../api/client";
import { useApi } from "../api/useApi";
import { useAuth } from "../auth/AuthProvider";
import { OnlinePill, PlatformIcon } from "../components/Badges";
import { formatBytes, formatDateTime } from "../format";

const SHELLS: Record<string, { value: Shell; label: string }[]> = {
  windows: [
    { value: "powershell", label: "PowerShell" },
    { value: "cmd", label: "cmd" },
  ],
  darwin: [
    { value: "zsh", label: "zsh" },
    { value: "sh", label: "sh" },
  ],
};

function toBase64(text: string): string {
  let bin = "";
  for (const b of new TextEncoder().encode(text)) bin += String.fromCharCode(b);
  return btoa(bin);
}

function fromBase64(data: string): Uint8Array {
  return Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
}

type Phase = "connecting" | "open" | "closed";

/** Bir kabuk oturumu: açılır, tuşları sırayla gönderir, çıktıyı uzun yoklamayla okur. */
function LiveTerminal({ machineId, shell, onEnd }: { machineId: string; shell: Shell; onEnd: () => void }) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const [phase, setPhase] = useState<Phase>("connecting");
  const [message, setMessage] = useState<string | null>(null);
  // Çeviri işlevi dil değişince yenilenir; oturum bu yüzden yeniden açılmamalıdır.
  const tr = useRef(t);
  const ended = useRef(onEnd);
  useEffect(() => {
    tr.current = t;
    ended.current = onEnd;
  });

  useEffect(() => {
    const css = getComputedStyle(document.documentElement);
    const term = new Terminal({
      cursorBlink: true,
      fontFamily: css.getPropertyValue("--ber-font-mono"),
      fontSize: 14,
      scrollback: 10000,
      theme: {
        background: css.getPropertyValue("--ber-terminal-bg").trim(),
        foreground: css.getPropertyValue("--ber-terminal-text").trim(),
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(host.current!);
    fit.fit();
    term.focus();

    let stopped = false;
    let base = "";
    let pending = "";
    let sending = false;
    let ready = false;

    const finish = (text: string) => {
      if (stopped) return;
      stopped = true;
      setPhase("closed");
      setMessage(text);
      term.options.cursorBlink = false;
      ended.current();
    };

    // Kabuk açılana kadar yazılanlar bekletilir; erken giden tuşu ajan uygulayamaz.
    // Tuşlar tek istek uçuşta olacak biçimde sırayla gider; bu sırada yazılanlar birleştirilir.
    const flush = async () => {
      if (sending || !ready || stopped) return;
      sending = true;
      try {
        while (pending && !stopped) {
          const chunk = pending.slice(0, 16_000);
          pending = pending.slice(chunk.length);
          await api(`${base}/input`, { method: "POST", body: { data: toBase64(chunk) } });
        }
      } catch (err) {
        finish(errorText(tr.current, err));
      } finally {
        sending = false;
      }
    };
    term.onData((d) => {
      pending += d;
      void flush();
    });

    let resizeTimer = 0;
    const observer = new ResizeObserver(() => {
      window.clearTimeout(resizeTimer);
      resizeTimer = window.setTimeout(() => fit.fit(), 80);
    });
    observer.observe(host.current!);
    term.onResize(({ cols, rows }) => {
      if (base && !stopped)
        void api(`${base}/resize`, { method: "POST", body: { cols, rows } }).catch(() => undefined);
    });

    const run = async () => {
      let after = 0;
      let state: Phase = "connecting";
      let failures = 0;
      try {
        const s = await api<{ id: string }>(`/api/v1/machines/${machineId}/terminal`, {
          method: "POST",
          body: { shell, cols: term.cols, rows: term.rows },
        });
        base = `/api/v1/machines/${machineId}/terminal/${s.id}`;
      } catch (err) {
        finish(errorText(tr.current, err));
        return;
      }
      if (stopped) {
        void api(base, { method: "DELETE" }).catch(() => undefined);
        return;
      }
      while (!stopped) {
        try {
          const o: TerminalOutput = await api<TerminalOutput>(`${base}/output?after=${after}&state=${state}`);
          failures = 0;
          if (stopped) return;
          if (o.data) term.write(fromBase64(o.data));
          after = o.offset;
          if (o.state !== state) {
            state = o.state;
            if (state === "open") {
              ready = true;
              setPhase("open");
              void flush();
            }
          }
          if (state === "closed") {
            finish(o.error || tr.current("terminal.exited", { code: o.exit_code }));
            return;
          }
        } catch (err) {
          // Kısa ağ kesintilerinde oturum sunucuda yaşar; aynı konumdan devam edilir.
          const gone = err instanceof ApiError && err.status >= 400 && err.status < 500;
          if (gone || ++failures > 10) {
            finish(errorText(tr.current, err));
            return;
          }
          await new Promise((r) => window.setTimeout(r, 1000));
        }
      }
    };
    void run();

    return () => {
      stopped = true;
      observer.disconnect();
      window.clearTimeout(resizeTimer);
      if (base) void api(base, { method: "DELETE" }).catch(() => undefined);
      term.dispose();
    };
  }, [machineId, shell]);

  return (
    <>
      <div className="terminal-status" role="status">
        <span
          className={`pill ${phase === "open" ? "pill-success" : phase === "closed" ? "pill-muted" : "pill-info"}`}
        >
          {t(`terminal.phase.${phase}`)}
        </span>
        <span className="muted small">{message ?? t(`terminal.phaseHint.${phase}`)}</span>
      </div>
      <div ref={host} className="terminal-host" data-testid="terminal" />
    </>
  );
}

function History({ machineId }: { machineId: string }) {
  const { t, i18n } = useTranslation();
  const [list] = useApi<{ items: TerminalSession[] }>(`/api/v1/terminal-sessions?machine_id=${machineId}`);
  if (list.status !== "ok" || list.data.items.length === 0) return null;
  return (
    <details className="card disclosure">
      <summary>{t("terminal.history", { count: list.data.items.length })}</summary>
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>{t("terminal.col.started")}</th>
              <th>{t("terminal.col.user")}</th>
              <th>{t("terminal.col.shell")}</th>
              <th>{t("terminal.col.transcript")}</th>
            </tr>
          </thead>
          <tbody>
            {list.data.items.map((s) => (
              <tr key={s.id}>
                <td>{formatDateTime(s.started_at, i18n.language)}</td>
                <td>{s.username}</td>
                <td className="mono">{s.shell}</td>
                <td>
                  {s.size > 0 ? (
                    <a href={`/api/v1/terminal-sessions/${s.id}/transcript`}>
                      {t("terminal.download")} ({formatBytes(s.size, i18n.language)})
                    </a>
                  ) : (
                    "—"
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  );
}

export default function TerminalPage() {
  const { id = "" } = useParams();
  const { t } = useTranslation();
  const { can } = useAuth();
  const [detail] = useApi<MachineDetail>(`/api/v1/machines/${id}`);
  const [remote, reload] = useApi<RemoteStatus>(`/api/v1/machines/${id}/remote`);
  const [shell, setShell] = useState<Shell | null>(null);
  const [session, setSession] = useState(0);
  const [active, setActive] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const onEnd = useCallback(() => setActive(false), []);

  const machine = detail.status === "ok" ? detail.data : null;
  const st = remote.status === "ok" ? remote.data : null;
  const back = (
    <Link to={`/makineler/${id}`} className="back-link">
      ← {machine?.machine.hostname ?? t("machines.title")}
    </Link>
  );
  if (!machine || !st) {
    const failed = detail.status === "error" ? detail.error : remote.status === "error" ? remote.error : null;
    return (
      <div className="page">
        {back}
        {failed ? (
          <div className="alert alert-danger" role="alert">
            {t(failed, { defaultValue: t("errors.unknown") })}
          </div>
        ) : (
          <p className="muted">{t("common.loading")}</p>
        )}
      </div>
    );
  }
  const m = machine.machine;
  const shells = SHELLS[m.os_platform] ?? [];
  const chosen = shell ?? shells[0]!.value;
  const ready = st.enabled && st.flags.terminal;

  async function enable() {
    setError(null);
    try {
      if (!st!.enabled) {
        const cur = await api<Record<string, unknown>>("/api/v1/settings/remote");
        await api("/api/v1/settings/remote", { method: "PUT", body: { ...cur, enabled: true } });
      }
      await api(`/api/v1/machines/${id}/remote/settings`, {
        method: "PUT",
        body: { ...st!.flags, terminal: true },
      });
      reload();
    } catch (err) {
      setError(errorText(t, err));
    }
  }

  return (
    <div className="page terminal-page">
      {back}
      <header className="page-header page-header-row">
        <div className="title-with-icon">
          <PlatformIcon platform={m.os_platform} />
          <div>
            <h1>
              {t("terminal.title")} · {m.hostname}
            </h1>
            <span className="pills">
              <OnlinePill online={machine.online} />
              <span className="tag">{m.os_platform === "windows" ? "SYSTEM" : "root"}</span>
            </span>
          </div>
        </div>
        {ready && (
          <div className="report-actions">
            <div className="segmented" role="group" aria-label={t("terminal.shell")}>
              {shells.map((s) => (
                <button
                  key={s.value}
                  type="button"
                  aria-pressed={chosen === s.value}
                  disabled={active}
                  onClick={() => setShell(s.value)}
                >
                  {s.label}
                </button>
              ))}
            </div>
            {active ? (
              <button
                type="button"
                className="btn btn-ghost"
                onClick={() => {
                  setActive(false);
                  setSession(0);
                }}
              >
                {t("terminal.disconnect")}
              </button>
            ) : (
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setSession((n) => n + 1);
                  setActive(true);
                }}
              >
                {t(session ? "terminal.reconnect" : "terminal.connect")}
              </button>
            )}
          </div>
        )}
      </header>
      {error && (
        <div className="alert alert-danger" role="alert">
          {error}
        </div>
      )}
      {!ready && (
        <section className="card card-body stack">
          <h2>{t("terminal.offTitle")}</h2>
          <p>{t(st.enabled ? "terminal.offMachine" : "terminal.offGlobal")}</p>
          {can("remote.settings") ? (
            <div>
              <button type="button" className="btn btn-primary" onClick={() => void enable()}>
                {t(st.enabled ? "terminal.enableMachine" : "terminal.enableBoth")}
              </button>
            </div>
          ) : (
            <p className="muted">{t("terminal.askAdmin")}</p>
          )}
        </section>
      )}
      {ready && session === 0 && (
        <section className="card card-body">
          <p className="muted">{t("terminal.intro")}</p>
        </section>
      )}
      {ready && session > 0 && <LiveTerminal key={session} machineId={id} shell={chosen} onEnd={onEnd} />}
      <History machineId={id} key={`h${session}${active}`} />
    </div>
  );
}
