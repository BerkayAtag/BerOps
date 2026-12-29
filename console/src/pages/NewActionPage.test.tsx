import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { App } from "../App";
import { AuthProvider } from "../auth/AuthProvider";
import i18n from "../i18n";
import { mockMatchMedia } from "../test/matchMedia";
import { ThemeProvider } from "../theme/ThemeProvider";

function json(body: unknown) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }),
  );
}

beforeEach(async () => {
  mockMatchMedia(false);
  await i18n.changeLanguage("tr");
});
afterEach(() => vi.unstubAllGlobals());

it("ön seçili makine ilk 500 kayıt dışında olsa da dağıtım hedefine eklenir", async () => {
  const id = "00000000-0000-4000-8000-000000000501";
  vi.stubGlobal(
    "fetch",
    vi.fn((input: string) => {
      const url = String(input);
      if (url.endsWith("/auth/me"))
        return json({
          user: { id: "u1", username: "test", role: "admin", source: "local" },
          permissions: ["actions.deploy_package", "machines.read"],
          csrf_token: "c",
        });
      if (url.startsWith("/api/v1/machines?")) {
        const page = new URLSearchParams(url.split("?")[1]).get("page") ?? "1";
        return json({
          items:
            page === "2"
              ? [{ id, hostname: "HEDEF-501", status: "active", os_platform: "windows" }]
              : Array.from({ length: 500 }, (_, i) => ({
                  id: `other-${i}`,
                  hostname: `PC-${i}`,
                  status: "active",
                  os_platform: "windows",
                })),
          total: 501,
          page: Number(page),
          page_size: 500,
        });
      }
      if (url === "/api/v1/packages")
        return json({ items: [{ id: "pkg", name: "Test", version: "1", platform: "windows" }] });
      if (url === "/api/v1/groups") return json({ items: [] });
      if (url === "/api/v1/actions") return json({ id: "test-action" });
      if (url.startsWith("/api/v1/actions/")) return Promise.resolve(new Response(null, { status: 404 }));
      return json({});
    }),
  );
  render(
    <MemoryRouter initialEntries={[`/aksiyonlar/yeni?kind=deploy_package&machines=${id}`]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
  expect(await screen.findByText("HEDEF-501", {}, { timeout: 1500 })).toBeInTheDocument();
  await userEvent.selectOptions(screen.getByRole("combobox", { name: "Paket" }), "pkg");
  await userEvent.click(screen.getByRole("button", { name: "Aksiyonu başlat" }));
  const call = vi.mocked(fetch).mock.calls.find(([url]) => url === "/api/v1/actions");
  expect(call).toBeDefined();
  expect(JSON.parse(String(call![1]?.body)).machine_ids).toEqual([id]);
});

it("bulunamayan ön seçili hedef için gönderimi engeller ve yeniden seçime izin verir", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: string) => {
      const url = String(input);
      if (url.endsWith("/auth/me"))
        return json({
          user: { id: "u1", username: "test", role: "admin", source: "local" },
          permissions: ["actions.deploy_package", "machines.read"],
          csrf_token: "c",
        });
      if (url.startsWith("/api/v1/machines?")) return json({ items: [], total: 0, page: 1, page_size: 500 });
      if (url === "/api/v1/packages" || url === "/api/v1/groups") return json({ items: [] });
      return json({});
    }),
  );
  render(
    <MemoryRouter initialEntries={["/aksiyonlar/yeni?kind=deploy_package&machines=missing"]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent("Ön seçili makinelerin tamamı yüklenemedi");
  expect(screen.getByRole("button", { name: "Aksiyonu başlat" })).toBeDisabled();
  await userEvent.click(screen.getByRole("button", { name: "Hedefleri yeniden seç" }));
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  expect(screen.getByRole("searchbox", { name: "Makine ara ve ekle" })).toBeInTheDocument();
});
