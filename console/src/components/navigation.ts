// Menü yapısı: solda yedi ana başlık, ilgili sayfalar başlığın altında sekme olarak. Yeni bir
// sayfa eklerken önce var olan bir başlığa sekme olarak eklenir; ana menü uzatılmaz.

export interface NavTab {
  key: string;
  to: string;
  perm?: string;
  /** Ayarlar yan menüsündeki öbek. */
  group?: string;
}

export interface NavSection {
  key: string;
  icon: string;
  tabs: NavTab[];
}

export const SECTIONS: NavSection[] = [
  {
    key: "dashboard",
    icon: "M4 13h6V4H4zM14 20h6V4h-6zM4 20h6v-3H4z",
    tabs: [{ key: "dashboard", to: "/" }],
  },
  {
    key: "machines",
    icon: "M3 5h18v11H3zM8 20h8M12 16v4",
    tabs: [
      { key: "machinesAll", to: "/makineler" },
      { key: "groups", to: "/gruplar" },
      { key: "agentDownload", to: "/ajan-indir" },
    ],
  },
  {
    key: "security",
    icon: "M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6zM9 12l2 2 4-4",
    tabs: [
      { key: "remediation", to: "/iyilestirme" },
      { key: "vulnerabilities", to: "/zafiyetler" },
      { key: "patches", to: "/yamalar" },
    ],
  },
  {
    key: "software",
    icon: "M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9",
    tabs: [
      { key: "catalog", to: "/katalog" },
      { key: "packages", to: "/paketler" },
    ],
  },
  { key: "actions", icon: "M5 4l14 8-14 8z", tabs: [{ key: "actions", to: "/aksiyonlar" }] },
  {
    key: "reports",
    icon: "M5 3h10l4 4v14H5zM9 17v-4M12 17v-7M15 17v-2",
    tabs: [
      { key: "reports", to: "/raporlar" },
      { key: "audit", to: "/denetim", perm: "audit.read" },
    ],
  },
  {
    key: "settings",
    icon: "M4 7h10M18 7h2M4 17h2M10 17h10M14 5v4M8 15v4",
    tabs: [
      { key: "settingsAgent", to: "/ayarlar/ajan", group: "agents" },
      { key: "settingsRemote", to: "/ayarlar/uzaktan", perm: "remote.settings", group: "agents" },
      { key: "settingsWindows", to: "/ayarlar/bakim-pencereleri", group: "deploy" },
      { key: "settingsTransfer", to: "/ayarlar/aktarim", group: "deploy" },
      { key: "settingsRelays", to: "/ayarlar/relay", group: "deploy" },
      { key: "settingsUsers", to: "/ayarlar/kullanicilar", perm: "users.manage", group: "access" },
      { key: "settingsAd", to: "/ayarlar/ad", perm: "ad.configure", group: "access" },
      { key: "settingsApiKeys", to: "/ayarlar/api-anahtarlari", perm: "users.manage", group: "access" },
      { key: "settingsCve", to: "/ayarlar/cve", group: "system" },
      { key: "settingsNotify", to: "/ayarlar/bildirimler", perm: "settings.write", group: "system" },
    ],
  },
];

export const SETTINGS_GROUPS = ["agents", "deploy", "access", "system"];

function matches(path: string, to: string) {
  return to === "/" ? path === "/" : path === to || path.startsWith(`${to}/`);
}

/** Adresin ait olduğu ana başlık; menüde olmayan sayfalarda (hesabım) undefined. */
export function sectionOf(path: string): NavSection | undefined {
  return SECTIONS.find((s) => s.tabs.some((t) => matches(path, t.to)));
}

/** Sekme çubuğu yalnızca liste sayfalarında gösterilir; detay sayfaları kendi geri bağlantısını taşır. */
export function isTabPage(path: string): boolean {
  return SECTIONS.some((s) => s.tabs.some((t) => t.to === path));
}
