import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../App";
import { DeployForm } from "./DeployForm";
import { AuthProvider } from "../auth/AuthProvider";
import i18n from "../i18n";
import { mockMatchMedia } from "../test/matchMedia";
import { ThemeProvider } from "../theme/ThemeProvider";

// Çok adımlı etkileşim testleri yüklü makinede varsayılan 5 saniyeyi aşabiliyor.
vi.setConfig({ testTimeout: 30_000 });

const posts: Record<string, unknown>[] = [];
const deploys: string[] = [];
let settingsPending = false;
let mac = false;
let holdPost: ((r: Response) => void) | null = null;
let holdPosts = false;
let holdAgent: ((r: Response) => void) | null = null;

beforeEach(async () => {
  posts.length = 0;
  deploys.length = 0;
  settingsPending = false;
  mac = holdPosts = false;
  holdPost = holdAgent = null;
  mockMatchMedia(false);
  await i18n.changeLanguage("tr");
  vi.stubGlobal("fetch", (input: string, init?: RequestInit) => {
    const url = String(input);
    const json = (body: unknown) => Promise.resolve(Response.json(body));
    if (url.endsWith("/auth/me"))
      return json({
        user: { id: "u", username: "test", role: "admin", source: "local" },
        permissions: [
          "actions.deploy_package",
          "actions.deploy_patch",
          "actions.run_command",
          "machines.read",
          "machines.manage",
          "agents.manage",
        ],
        csrf_token: "c",
      });
    if (url.endsWith("/auth/logout")) return json({});
    if (url === "/api/v1/actions" && init?.method === "POST") {
      posts.push(JSON.parse(String(init.body)));
      if (holdPosts) return new Promise<Response>((r) => (holdPost = r));
      return Promise.resolve(new Response(null, { status: 400 }));
    }
    if (url === "/api/v1/agent-installers/library") return new Promise<Response>((r) => (holdAgent = r));
    if (url.startsWith("/api/v1/machines") && mac)
      return json({
        items: [
          { id: "m1", hostname: "pc-1", os_platform: "windows" },
          { id: "m2", hostname: "mac-1", os_platform: "darwin" },
        ],
        total: 2,
        page: 1,
        page_size: 500,
      });
    if (url === "/api/v1/catalog/deploy") {
      deploys.push(url);
      return new Promise<Response>(() => {});
    }
    if (url.startsWith("/api/v1/catalog"))
      return json({ items: [{ id: "c1", name: "Katalog", platform: "windows", version: "1" }], total: 1 });
    if (url.startsWith("/api/v1/machines"))
      return json({
        items: [{ id: "m1", hostname: "pc-1", os_platform: "windows" }],
        total: 1,
        page: 1,
        page_size: 500,
      });
    if (url.startsWith("/api/v1/packages"))
      return json({
        items: [
          {
            id: "pkg",
            name: "Deneme",
            version: "1.0",
            platform: "windows",
            installer: "msi",
            file_size: 1,
            created_at: "2026-01-01T00:00:00Z",
          },
        ],
      });
    if (url === "/api/v1/groups") return json({ items: [{ id: "g1", name: "Pilot", members: 3 }], tags: [] });
    if (url === "/api/v1/settings/transfer" && settingsPending) return new Promise<Response>(() => {});
    if (url === "/api/v1/settings/transfer")
      return json({ per_client_kbps: 1000, default_expiry_hours: 24, command_approval: false });
    return json({ items: [], total: 0, page: 1, page_size: 25 });
  });
});
afterEach(() => vi.unstubAllGlobals());

function open(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const dialog = () => screen.getByRole("dialog", { hidden: false });
const tab = (name: RegExp) => within(dialog()).getByRole("tab", { name });
const unload = () => {
  const e = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(e);
  return e.defaultPrevented;
};

it("küçült, gez, geri getir: taslak korunur; kirli taslak onayla kapanır", async () => {
  const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true);
  vi.stubGlobal("confirm", confirm);
  const user = open("/aksiyonlar");
  await user.click(await screen.findByRole("link", { name: "Yeni aksiyon" }));
  expect(unload()).toBe(false);
  await user.click(within(dialog()).getByRole("radio", { name: "Komut çalıştırma" }));
  await user.type(within(dialog()).getByRole("textbox", { name: /^Komut/ }), "hostname");
  expect(unload()).toBe(true);

  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  const restore = screen.getByRole("button", { name: /^Geri getir/ });
  expect(restore).toHaveFocus();

  await user.click(screen.getByRole("link", { name: "Makineler" }));
  await user.click(screen.getByRole("button", { name: /^Geri getir/ }));
  expect(within(dialog()).getByDisplayValue("hostname")).toBeInTheDocument();

  await user.click(within(dialog()).getByRole("button", { name: "Kapat" }));
  expect(dialog()).toBeInTheDocument();
  await user.click(within(dialog()).getByRole("button", { name: "Kapat" }));
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(confirm).toHaveBeenCalledTimes(2);
  expect(unload()).toBe(false);
});

it("üç bağımsız taslak tutar ve oturum kapanınca siler", async () => {
  const user = open("/aksiyonlar");
  const link = await screen.findByRole("link", { name: "Yeni aksiyon" });
  for (const name of ["Bir", "İki", "Üç"]) {
    await user.click(link);
    await user.click(tab(/^Zamanlama/));
    await user.type(within(dialog()).getByRole("textbox", { name: /^Aksiyon adı/ }), name);
    await user.click(within(dialog()).getByRole("button", { name: "Küçült" }));
  }
  expect(screen.getAllByRole("button", { name: /^Geri getir/ })).toHaveLength(3);
  await user.click(screen.getByRole("button", { name: /^Geri getir: İki/ }));
  expect(within(dialog()).getByDisplayValue("İki")).toBeInTheDocument();
  await user.click(within(dialog()).getByRole("button", { name: "Küçült" }));
  await user.click(screen.getByRole("button", { name: "Çıkış yap" }));
  expect(screen.queryByRole("button", { name: /^Geri getir/ })).not.toBeInTheDocument();
});

it("adres parametreleri pencereyi ön seçimlerle açar", async () => {
  open("/aksiyonlar/yeni?kind=deploy_package&package=pkg&groups=g1");
  const window_ = await screen.findByRole("dialog");
  expect(await within(window_).findByRole("option", { name: /Deneme/, selected: true })).toBeInTheDocument();
  expect(within(window_).getByRole("checkbox", { name: /Pilot/, hidden: true })).toBeChecked();
});

it("paket listesindeki Gönder, sayfadan ayrılmadan pencereyi açar", async () => {
  const user = open("/paketler");
  await user.click(await screen.findByRole("link", { name: "Gönder: Deneme" }));
  expect(await within(dialog()).findByRole("option", { name: /Deneme/, selected: true })).toBeInTheDocument();
  await user.click(within(dialog()).getByRole("button", { name: "Küçült" }));
  expect(screen.getByRole("link", { name: "Gönder: Deneme" })).toBeInTheDocument();
});

it("erteleme alanları boşaltılabilir, hazır seçenekler gövdeye yazılır, süre çakışması engeller", async () => {
  vi.stubGlobal("confirm", () => true);
  const user = open("/aksiyonlar/yeni?kind=bundle&groups=g1");
  await user.type(await screen.findByLabelText("Toplu paket adı"), "Yama");
  await user.click(tab(/^Yeniden başlatma/));
  await user.click(screen.getByRole("button", { name: "Sona yeniden başlatma adımı ekle" }));
  const panel = () => within(dialog()).getByRole("tabpanel");
  const limit = () => within(panel()).getByRole("spinbutton", { name: "Erteleme hakkı (0–5)" });
  const send = () => within(dialog()).getByRole("button", { name: "Gönder" });
  await user.type(within(panel()).getByRole("textbox"), "Yeniden başlatılacak");
  await user.clear(limit());
  expect(limit()).toHaveValue(null);
  expect(send()).toBeDisabled();
  await user.type(limit(), "5");
  expect(limit()).toHaveValue(5);
  await user.click(within(panel()).getByRole("button", { name: "Her erteleme (dakika): 4 sa" }));

  await user.click(tab(/^Zamanlama/));
  const expires = within(panel()).getByRole("spinbutton", { name: /^Geçerlilik/ });
  await user.type(expires, "2");
  expect(send()).toBeDisabled();
  await user.clear(expires);
  await user.click(send());
  expect(posts).toHaveLength(1);
  expect(posts[0]).toMatchObject({
    kind: "bundle",
    group_ids: ["g1"],
    steps: [{ kind: "restart", prompt: { deferrals: 5, defer_minutes: 240, seconds: 300 } }],
  });
});

it("aynı anda iki gönderim tek POST üretir", async () => {
  open("/aksiyonlar/yeni?kind=deploy_package&package=pkg&groups=g1");
  const send = await screen.findByRole("button", { name: "Gönder" });
  await within(dialog()).findByRole("option", { name: /Deneme/, selected: true });
  act(() => {
    send.click();
    send.click();
  });
  expect(posts).toHaveLength(1);
});

it("yinelenen makine kimliği taslağı kirli yapmaz", async () => {
  const confirm = vi.fn(() => false);
  vi.stubGlobal("confirm", confirm);
  const user = open("/aksiyonlar/yeni?machines=m1,m1");
  await screen.findByRole("dialog");
  await user.click(tab(/^Hedef/));
  await within(dialog()).findByRole("button", { name: "Çıkar" });
  await user.click(within(dialog()).getByRole("button", { name: "Kapat" }));
  expect(confirm).not.toHaveBeenCalled();
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("tür değişince bildirim ve yineleme sıfırlanır", async () => {
  const user = open("/aksiyonlar/yeni?kind=deploy_package&groups=g1");
  await screen.findByRole("dialog");
  const panel = () => within(dialog()).getByRole("tabpanel");
  const retry = () => within(panel()).getByRole("spinbutton", { name: "Yeniden deneme sayısı" });
  await user.click(tab(/^Zamanlama/));
  await user.clear(retry());
  await user.type(retry(), "2");
  await user.click(tab(/^Kullanıcı bildirimi/));
  await user.click(within(panel()).getByRole("switch"));
  await user.click(tab(/^İçerik/));
  await user.click(within(panel()).getByRole("radio", { name: "Komut çalıştırma" }));
  await user.click(within(panel()).getByRole("radio", { name: "Paket dağıtımı" }));
  await user.click(tab(/^Kullanıcı bildirimi/));
  expect(within(panel()).getByRole("switch")).not.toBeChecked();
  await user.click(tab(/^Zamanlama/));
  expect(retry()).toHaveValue(0);
});

it("ayarlar yüklenmeden etkileşimli gönderim yapılamaz; süre girilince açılır", async () => {
  settingsPending = true;
  const user = open("/aksiyonlar/yeni?kind=deploy_package&package=pkg&groups=g1");
  await screen.findByRole("dialog");
  const panel = () => within(dialog()).getByRole("tabpanel");
  const send = () => within(dialog()).getByRole("button", { name: "Gönder" });
  await user.click(tab(/^Kullanıcı bildirimi/));
  await user.click(within(panel()).getByRole("switch"));
  await user.type(within(panel()).getByRole("textbox"), "Kurulum");
  expect(send()).toBeDisabled();
  await user.click(tab(/^Zamanlama/));
  await user.type(within(panel()).getByRole("spinbutton", { name: /^Geçerlilik/ }), "24");
  expect(send()).toBeEnabled();
});

it("açan öğe kaybolduysa kapatınca odak sayfa içeriğine gider", async () => {
  const user = open("/aksiyonlar/yeni");
  await screen.findByRole("dialog");
  await user.click(within(dialog()).getByRole("button", { name: "Küçült" }));
  await user.click(screen.getByRole("button", { name: /^Geri getir/ }));
  await user.click(within(dialog()).getByRole("button", { name: "Kapat" }));
  expect(screen.getByRole("main")).toHaveFocus();
});

it("katalog dağıtımında aynı anda iki tık tek POST üretir", async () => {
  const user = userEvent.setup();
  render(
    <DeployForm
      item={{ id: "c1", name: "Katalog", platform: "windows" }}
      onDone={() => {}}
      onCancel={() => {}}
    />,
  );
  await user.click(await screen.findByRole("checkbox", { name: "Pilot" }));
  const send = screen.getByRole("button", { name: "Hazırla ve gönder" });
  act(() => {
    send.click();
    send.click();
  });
  expect(deploys).toHaveLength(1);
});

it("karışık platformda komut gönderilemez ve kabuk özette görünür", async () => {
  mac = true;
  const user = open("/aksiyonlar/yeni?kind=run_command&machines=m2");
  await screen.findByRole("dialog");
  await user.type(within(dialog()).getByRole("textbox", { name: /^Komut/ }), "ls");
  const send = () => within(dialog()).getByRole("button", { name: "Gönder" });
  await vi.waitFor(() => expect(send()).toBeEnabled());
  await user.click(tab(/^Özet/));
  expect(within(dialog()).getByRole("tabpanel")).toHaveTextContent("zsh");
  await user.click(tab(/^Hedef/));
  await user.click(await within(dialog()).findByRole("checkbox", { name: "pc-1 seç" }));
  expect(send()).toBeDisabled();
});

it("toplu pakette adım platformu hedefle uyuşmazsa hazır sayılmaz", async () => {
  mac = true;
  const user = open("/aksiyonlar/yeni?kind=bundle&machines=m2");
  await user.type(await screen.findByLabelText("Toplu paket adı"), "Yama");
  await user.click(within(dialog()).getByRole("button", { name: /paket/i }));
  await user.selectOptions(within(dialog()).getByRole("combobox", { name: /paket/i }), "pkg");
  expect(within(dialog()).getByRole("button", { name: "Gönder" })).toBeDisabled();
  expect(within(dialog()).getByRole("button", { name: /paket platformu/ })).toBeInTheDocument();
});

it("gönderim sürerken kapatılamaz; küçültülmüşse yönlendirme yapılmaz", async () => {
  holdPosts = true;
  const user = open("/aksiyonlar/yeni?kind=deploy_package&package=pkg&groups=g1");
  await screen.findByRole("dialog");
  await within(dialog()).findByRole("option", { name: /Deneme/, selected: true });
  await user.click(within(dialog()).getByRole("button", { name: "Gönder" }));
  expect(within(dialog()).getByRole("button", { name: "Kapat" })).toBeDisabled();
  await user.click(within(dialog()).getByRole("button", { name: "Küçült" }));
  expect(screen.getByRole("button", { name: /^Kapat:/ })).toBeDisabled();
  await act(async () => holdPost!(Response.json({ id: "a1" })));
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: /^Geri getir/ }));
  expect(within(dialog()).getByRole("link", { name: "Aksiyonu aç" })).toHaveAttribute(
    "href",
    "/aksiyonlar/a1",
  );
});

it("geç gelen hazır ajan paketi sonradan yapılan seçimi ezmez", async () => {
  const user = open("/aksiyonlar/yeni?kind=update_agent");
  await screen.findByRole("dialog");
  const select = () => within(dialog()).getByRole("combobox", { name: /Paket/ });
  await within(dialog()).findByRole("option", { name: /Deneme/ });
  await user.click(within(dialog()).getAllByRole("button", { name: /Windows/ })[0]!);
  await user.click(within(dialog()).getByRole("radio", { name: "Paket dağıtımı" }));
  await act(async () => holdAgent!(Response.json({ id: "pkg" })));
  expect(select()).toHaveValue("");
});
