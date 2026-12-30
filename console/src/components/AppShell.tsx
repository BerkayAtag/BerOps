import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { NavLink, useLocation } from "react-router";
import { errorKey, type Me } from "../api/client";
import { useAuth } from "../auth/AuthProvider";
import { ActionWindows } from "./ActionWindows";
import { LanguageToggle } from "./LanguageToggle";
import { Logo } from "./Logo";
import { BerAI } from "./BerAI";
import { isTabPage, sectionOf, SECTIONS, SETTINGS_GROUPS, type NavTab } from "./navigation";
import { ThemeToggle } from "./ThemeToggle";

export function AppShell({ me, children }: { me: Me; children: ReactNode }) {
  const { t } = useTranslation();
  const { logout, can } = useAuth();
  const { pathname } = useLocation();
  const [navOpen, setNavOpen] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);
  const [loggingOut, setLoggingOut] = useState(false);
  const name = me.user.display_name || me.user.username;

  const visible = (tabs: NavTab[]) => tabs.filter((x) => !x.perm || can(x.perm));
  const section = sectionOf(pathname);
  const tabs = section && isTabPage(pathname) ? visible(section.tabs) : [];
  const settings = section?.key === "settings";

  async function handleLogout() {
    setLoggingOut(true);
    setLogoutError(null);
    try {
      await logout();
    } catch (err) {
      setLogoutError(errorKey(err));
    } finally {
      setLoggingOut(false);
    }
  }

  const tabLink = (x: NavTab) => (
    <NavLink key={x.key} to={x.to} className={({ isActive }) => (isActive ? "active" : undefined)}>
      {t(`nav.${x.key}`)}
    </NavLink>
  );

  return (
    <ActionWindows key={me.user.id}>
      <div className="shell">
        <header className="topbar">
          <button
            type="button"
            className="icon-btn nav-toggle"
            aria-label={t("common.menu")}
            aria-expanded={navOpen}
            onClick={() => setNavOpen((v) => !v)}
          >
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M4 7h16M4 12h16M4 17h16" />
            </svg>
          </button>
          <Logo />
          <div className="topbar-spacer" />
          {can("machines.read") && <BerAI />}
          <LanguageToggle />
          <ThemeToggle />
          <NavLink to="/hesap" className="user-chip">
            <span className="user-avatar" aria-hidden="true">
              {name.slice(0, 1).toLocaleUpperCase("tr-TR")}
            </span>
            <span className="user-meta">
              <span className="user-name">{name}</span>
              <span className={`role-badge role-${me.user.role}`}>{t(`roles.${me.user.role}`)}</span>
            </span>
          </NavLink>
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            disabled={loggingOut}
            onClick={() => void handleLogout()}
          >
            {t("common.logout")}
          </button>
        </header>
        <nav className={`sidebar${navOpen ? " open" : ""}`} aria-label={t("nav.label")}>
          <ul>
            {SECTIONS.map((s) => {
              const first = visible(s.tabs)[0];
              if (!first) return null;
              const active = section?.key === s.key;
              return (
                <li key={s.key}>
                  <NavLink
                    to={first.to}
                    className={active ? "active" : undefined}
                    aria-current={active ? "page" : undefined}
                    onClick={() => setNavOpen(false)}
                  >
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path d={s.icon} />
                    </svg>
                    <span>{t(`nav.section.${s.key}`)}</span>
                  </NavLink>
                </li>
              );
            })}
          </ul>
        </nav>
        <main className="content">
          {logoutError && <p role="alert">{t(logoutError, { defaultValue: t("errors.unknown") })}</p>}
          {settings ? (
            <div className="settings-layout">
              <nav className="settings-nav" aria-label={t("nav.section.settings")}>
                {SETTINGS_GROUPS.map((g) => {
                  const list = visible(section.tabs).filter((x) => x.group === g);
                  return (
                    list.length > 0 && (
                      <div key={g}>
                        <p>{t(`nav.settingsGroup.${g}`)}</p>
                        {list.map(tabLink)}
                      </div>
                    )
                  );
                })}
              </nav>
              <div>{children}</div>
            </div>
          ) : (
            <>
              {tabs.length > 1 && (
                <nav className="section-tabs" aria-label={t(`nav.section.${section!.key}`)}>
                  {tabs.map(tabLink)}
                </nav>
              )}
              {children}
            </>
          )}
        </main>
      </div>
    </ActionWindows>
  );
}
