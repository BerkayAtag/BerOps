import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { ActionForm } from "./ActionForm";
import { ActionWindowsContext, type CatalogDraft, type WindowMeta } from "./windowContext";
import { DeployForm } from "./DeployForm";
import "./ActionWindows.css";

const MAX_WINDOWS = 5;

type Win = { id: number; sent?: boolean } & (
  { query: string; catalog?: never } | { query?: never; catalog: CatalogDraft }
);

const FOCUSABLE =
  'a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

export function ActionWindows({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [wins, setWins] = useState<Win[]>([]);
  const [activeId, setActiveId] = useState<number | null>(null);
  const [meta, setMeta] = useState<Record<number, WindowMeta>>({});
  // Olay işleyicileri güncel listeyi buradan okur; böylece open/openCatalog kararlı kalır.
  const state = useRef({ wins, meta, next: 1, tokens: new Set<string>() });
  useEffect(() => {
    state.current.wins = wins;
    state.current.meta = meta;
  }, [wins, meta]);
  const opener = useRef<HTMLElement | null>(null);
  const dockButtons = useRef(new Map<number, HTMLButtonElement>());
  const focusAfter = useRef<{ dock: number } | "opener" | null>(null);

  const show = useCallback((id: number) => {
    if (document.activeElement instanceof HTMLElement && document.activeElement !== document.body)
      opener.current = document.activeElement;
    setActiveId(id);
  }, []);

  const add = useCallback(
    (win: { query: string } | { catalog: CatalogDraft }) => {
      const current = state.current;
      if (current.wins.length >= MAX_WINDOWS) {
        window.alert(t("window.limit", { max: MAX_WINDOWS }));
        return;
      }
      const id = current.next++;
      current.wins = [...current.wins, { id, ...win }];
      setWins(current.wins);
      show(id);
    },
    [show, t],
  );

  const api = useMemo(
    () => ({
      open(query: string, token?: string) {
        if (token) {
          if (state.current.tokens.has(token)) return;
          state.current.tokens.add(token);
        }
        const same = state.current.wins.find(
          (x) => x.query === query && !state.current.meta[x.id]?.dirty && !x.sent,
        );
        if (same) show(same.id);
        else add({ query });
      },
      openCatalog(draft: CatalogDraft) {
        const same = state.current.wins.find(
          (x) => x.catalog?.item.id === draft.item.id && x.catalog.remediation === draft.remediation,
        );
        if (same) show(same.id);
        else add({ catalog: draft });
      },
    }),
    [add, show],
  );

  const remove = useCallback((id: number) => {
    state.current.wins = state.current.wins.filter((x) => x.id !== id);
    setWins(state.current.wins);
    setActiveId((a) => (a === id ? null : a));
    setMeta((m) => Object.fromEntries(Object.entries(m).filter(([k]) => Number(k) !== id)));
  }, []);

  function close(id: number) {
    if (state.current.meta[id]?.sending) return;
    if (state.current.meta[id]?.dirty && !window.confirm(t("window.discard"))) return;
    focusAfter.current = "opener";
    remove(id);
  }

  const markSent = useCallback((id: number) => {
    state.current.wins = state.current.wins.map((x) => (x.id === id ? { ...x, sent: true } : x));
    setWins(state.current.wins);
    setMeta((m) => (m[id] ? { ...m, [id]: { ...m[id], dirty: false, sending: false } } : m));
  }, []);

  const minimize = useCallback((id: number) => {
    focusAfter.current = { dock: id };
    setActiveId(null);
  }, []);

  const report = useCallback((id: number, next: WindowMeta) => {
    setMeta((m) => {
      const old = m[id];
      return old &&
        old.title === next.title &&
        old.detail === next.detail &&
        old.dirty === next.dirty &&
        old.sending === next.sending
        ? m
        : { ...m, [id]: next };
    });
  }, []);

  useEffect(() => {
    const target = focusAfter.current;
    if (activeId !== null || !target) return;
    focusAfter.current = null;
    if (target === "opener") {
      // Açan öğe artık yoksa kalan taslağa, o da yoksa sayfa içeriğine odaklanılır.
      const dock = dockButtons.current.values().next().value;
      const main = document.querySelector<HTMLElement>("main");
      if (opener.current?.isConnected) opener.current.focus();
      else if (dock) dock.focus();
      else if (main) {
        main.tabIndex = -1;
        main.focus();
      }
    } else dockButtons.current.get(target.dock)?.focus();
  }, [activeId, wins]);

  const dirty = wins.some((x) => meta[x.id]?.dirty);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const docked = wins.filter((x) => x.id !== activeId);

  return (
    <ActionWindowsContext.Provider value={api}>
      <div className={`aw-host${docked.length ? " aw-has-dock" : ""}`} inert={activeId !== null}>
        {children}
      </div>
      {wins.map((win) => (
        <Frame
          key={win.id}
          win={win}
          title={meta[win.id]?.title ?? t("actions.wizard.title")}
          visible={win.id === activeId}
          report={report}
          minimize={minimize}
          close={close}
          remove={remove}
          sending={!!meta[win.id]?.sending}
          markSent={markSent}
        />
      ))}
      {docked.length > 0 && (
        <nav className="aw-dock" aria-label={t("window.dock")}>
          {docked.map((win) => {
            const m = meta[win.id];
            const title = m?.title ?? t("actions.wizard.title");
            return (
              <span className="aw-chip" key={win.id}>
                <button
                  type="button"
                  className="aw-restore"
                  aria-label={`${t("window.restore")}: ${title} · ${m?.detail ?? ""}`}
                  ref={(el) => {
                    if (el) dockButtons.current.set(win.id, el);
                    else dockButtons.current.delete(win.id);
                  }}
                  onClick={() => show(win.id)}
                >
                  <span className="strong">{title}</span>
                  <span className="muted small">{m?.detail}</span>
                </button>
                <button
                  type="button"
                  className="aw-icon"
                  aria-label={`${t("window.close")}: ${title}`}
                  disabled={m?.sending}
                  onClick={() => close(win.id)}
                >
                  ×
                </button>
              </span>
            );
          })}
        </nav>
      )}
    </ActionWindowsContext.Provider>
  );
}

/** Modal davranışı: odak pencerede kalır, Esc küçültür. Üstte açık yerel <dialog> (BerAI) varsa karışılmaz. */
function useModalKeys(ref: RefObject<HTMLDivElement | null>, active: boolean, onEscape: () => void) {
  useEffect(() => {
    const dialog = ref.current;
    if (!active || !dialog) return;
    if (!dialog.contains(document.activeElement)) dialog.focus();
    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement;
      if (e.defaultPrevented || target.closest?.("dialog[open]")) return;
      if (e.key === "Escape") {
        e.preventDefault();
        onEscape();
        return;
      }
      if (e.key !== "Tab") return;
      const list = Array.from(dialog!.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
        (el) => !el.closest("[hidden]"),
      );
      const first = list[0];
      const last = list[list.length - 1];
      if (!first || !last) return;
      const at = document.activeElement;
      if (!dialog!.contains(at) || (e.shiftKey && (at === first || at === dialog))) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      } else if (!e.shiftKey && at === last) {
        e.preventDefault();
        first.focus();
      }
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [ref, active, onEscape]);
}

function Frame({
  win,
  title,
  visible,
  report,
  minimize,
  close,
  remove,
  sending,
  markSent,
}: {
  win: Win;
  title: string;
  visible: boolean;
  report: (id: number, meta: WindowMeta) => void;
  minimize: (id: number) => void;
  close: (id: number) => void;
  remove: (id: number) => void;
  sending: boolean;
  markSent: (id: number) => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const ref = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const [max, setMax] = useState(false);
  const [queued, setQueued] = useState<number | null>(null);
  const id = win.id;
  const onMeta = useCallback((m: WindowMeta) => report(id, m), [report, id]);
  const onEscape = useCallback(() => minimize(id), [minimize, id]);
  useModalKeys(ref, visible, onEscape);
  // Gönderim yanıtı geldiğinde pencerenin güncel durumuna bakılır.
  const live = useRef({ mounted: true, visible });
  useEffect(() => {
    live.current = { mounted: true, visible };
    return () => {
      live.current.mounted = false;
    };
  }, [visible]);
  const [sentAction, setSentAction] = useState<string | null>(null);

  return (
    <div className="aw-layer" hidden={!visible}>
      <div
        ref={ref}
        className={`aw-window${max ? " aw-max" : ""}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
      >
        <header className="aw-titlebar">
          <h2 id={titleId}>{title}</h2>
          <button type="button" className="aw-icon" aria-label={t("window.minimize")} onClick={onEscape}>
            –
          </button>
          <button
            type="button"
            className="aw-icon"
            aria-label={t(max ? "window.shrink" : "window.maximize")}
            onClick={() => setMax((v) => !v)}
          >
            {max ? "❐" : "□"}
          </button>
          <button
            type="button"
            className="aw-icon"
            aria-label={t("window.close")}
            disabled={sending}
            onClick={() => close(id)}
          >
            ×
          </button>
        </header>
        {win.catalog ? (
          <div className="aw-body">
            {queued === null ? (
              <DeployForm
                item={win.catalog.item}
                remediation={win.catalog.remediation}
                onMeta={onMeta}
                onCancel={() => close(id)}
                onDone={(count) => {
                  win.catalog.onDone(count);
                  onMeta({ title: win.catalog.item.name, detail: "", dirty: false });
                  setQueued(count);
                }}
              />
            ) : (
              <p role="status">{t("catalog.queued", { name: win.catalog.item.name, count: queued })}</p>
            )}
          </div>
        ) : sentAction ? (
          <div className="aw-body">
            <p role="status">
              {t("window.sent")}{" "}
              <Link to={`/aksiyonlar/${sentAction}`} onClick={() => remove(id)}>
                {t("window.viewSent")}
              </Link>
            </p>
          </div>
        ) : (
          <ActionForm
            query={win.query}
            visible={visible}
            onMeta={onMeta}
            onDone={(actionId) => {
              if (!live.current.mounted) return;
              // Küçültülmüşse kullanıcı başka sayfadadır; yönlendirme yerine bağlantı gösterilir.
              if (!live.current.visible) {
                setSentAction(actionId);
                markSent(id);
                return;
              }
              remove(id);
              void navigate(`/aksiyonlar/${actionId}`);
            }}
          />
        )}
      </div>
    </div>
  );
}
