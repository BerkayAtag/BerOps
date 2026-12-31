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

it("yeniden gönderimde eski hedefleri ve URL hedeflerini taşımaz", async () => {
  const fetcher = vi.fn((url: string, init?: RequestInit) => {
    if (url.endsWith("/auth/me"))
      return json({
        user: { id: "u", username: "test", role: "admin", source: "local" },
        permissions: ["actions.run_command", "machines.read", "actions.deploy_package"],
        csrf_token: "c",
      });
    if (url.endsWith("/old/baseline"))
      return json({
        name: "Pilot",
        steps: [
          { kind: "run_command", shell: "cmd", command: "hostname" },
          {
            kind: "deploy_package",
            package_id: "pkg",
            prompt: { operation: "deploy_package", seconds: 123, message: "Kurulum uyarısı" },
          },
        ],
        machine_ids: ["old"],
      });
    if (init?.method === "POST") throw Error("Beklenmeyen gönderim");
    return json({ items: [], total: 0 });
  });
  vi.stubGlobal("fetch", fetcher);
  render(
    <MemoryRouter initialEntries={["/aksiyonlar/yeni?baseline=old&machines=old"]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
  expect(await screen.findByDisplayValue("Pilot")).toBeInTheDocument();
  expect(screen.getByDisplayValue("hostname")).toBeInTheDocument();
  expect(screen.getByDisplayValue("Kurulum uyarısı")).toBeInTheDocument();
  expect(screen.getByDisplayValue("123")).toBeInTheDocument();
  expect(
    fetcher.mock.calls.some(([url, init]) => url.includes("page_size=500") || init?.method === "POST"),
  ).toBe(false);
});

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
      return json({ items: [], total: 0 });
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
  await userEvent.click(screen.getByRole("button", { name: "Gönder" }));
  const call = vi.mocked(fetch).mock.calls.find(([url]) => url === "/api/v1/actions");
  expect(call).toBeDefined();
  expect(JSON.parse(String(call![1]?.body)).machine_ids).toEqual([id]);
});

it("toplu paketi onaydan sonra tek istekle ve adım sırasıyla gönderir", async () => {
  vi.stubGlobal("confirm", vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true));
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      if (url.endsWith("/auth/me"))
        return json({
          user: { id: "u1", username: "test", role: "admin", source: "local" },
          permissions: ["actions.deploy_package", "actions.run_command", "machines.read"],
          csrf_token: "c",
        });
      if (url.startsWith("/api/v1/machines?"))
        return json({
          items: [{ id: "m", hostname: "PILOT", status: "active", os_platform: "windows" }],
          total: 1,
        });
      if (url.endsWith("/packages"))
        return json({ items: [{ id: "pkg", name: "Test", version: "1", platform: "windows" }] });
      if (url.endsWith("/actions")) return new Response(null, { status: 400 });
      return json({ items: [] });
    }),
  );
  render(
    <MemoryRouter initialEntries={["/aksiyonlar/yeni?kind=bundle&machines=m"]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
  await screen.findByText("PILOT");
  await userEvent.type(screen.getByLabelText("Toplu paket adı"), "Pilot");
  await userEvent.click(screen.getByText("+ Paket dağıtımı"));
  await userEvent.selectOptions(screen.getByLabelText("Paket"), "pkg");
  await userEvent.click(screen.getByText("+ PowerShell"));
  await userEvent.type(screen.getByLabelText("PowerShell"), "Get-Date");
  const send = screen.getByRole("button", { name: "Gönder" });
  const calls = () => vi.mocked(fetch).mock.calls.filter(([url]) => url === "/api/v1/actions");
  await userEvent.click(send);
  expect(calls()).toHaveLength(0);
  await userEvent.click(send);
  expect(calls()).toHaveLength(1);
  expect(JSON.parse(String(calls()[0]![1]?.body))).toMatchObject({
    kind: "bundle",
    machine_ids: ["m"],
    steps: [
      { kind: "deploy_package", package_id: "pkg" },
      { kind: "run_command", shell: "powershell", command: "Get-Date" },
    ],
  });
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
      return json({ items: [], total: 0 });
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
  expect(screen.getByRole("button", { name: "Gönder" })).toBeDisabled();
  await userEvent.click(screen.getByRole("button", { name: "Hedefleri yeniden seç" }));
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  expect(
    screen.getByRole("searchbox", { name: "Ad, IP, kullanıcı, model veya seri no ara" }),
  ).toBeInTheDocument();
});
