import { createContext, useContext } from "react";

export type CatalogDraft = {
  item: { id: string; name: string; platform: "windows" | "darwin" };
  remediation?: "app" | "patch";
  onDone: (machines: number) => void;
};

export type WindowMeta = { title: string; detail: string; dirty: boolean; sending?: boolean };

export type ActionWindowsApi = {
  /** /aksiyonlar/yeni sorgusuyla bir aksiyon penceresi açar. token, aynı isteğin iki kez işlenmesini önler. */
  open: (query: string, token?: string) => void;
  openCatalog: (draft: CatalogDraft) => void;
};

export const ActionWindowsContext = createContext<ActionWindowsApi | null>(null);

/** Uygulama kabuğu dışında (tek başına sayfa testleri) null döner. */
export function useActionWindows(): ActionWindowsApi | null {
  return useContext(ActionWindowsContext);
}
