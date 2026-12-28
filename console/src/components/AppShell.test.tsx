import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router";
import i18n from "../i18n";
import { App } from "../App";
import { AuthProvider } from "../auth/AuthProvider";
import { mockMatchMedia } from "../test/matchMedia";
import { ThemeProvider } from "../theme/ThemeProvider";

function renderAs(role: "admin" | "readonly", permissions: string[], path = "/hesap") {
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      const body = url.endsWith("/auth/me")
        ? {
            user: { id: "u1", username: "ayse", display_name: "", role, source: "local" },
            permissions,
            csrf_token: "c",
          }
        : {};
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: url.endsWith("/auth/me") ? 200 : 404,
          headers: { "Content-Type": "application/json" },
        }),
      );
    }),
  );
  return render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider>
        <AuthProvider>
          <App />
        </AuthProvider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

beforeEach(async () => {
  mockMatchMedia(false);
  await i18n.changeLanguage("tr");
});

afterEach(() => vi.unstubAllGlobals());

describe("menü", () => {
  it("çıkış başarısızsa oturumu korur ve yeniden denemeye izin verir", async () => {
    renderAs("admin", ["machines.read"]);
    await screen.findByRole("heading", { name: "Hesabım" });
    vi.mocked(fetch).mockResolvedValueOnce(
      new Response(JSON.stringify({ code: "internal" }), { status: 500 }),
    );
    await userEvent.click(screen.getByRole("button", { name: "Çıkış yap" }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Hesabım" })).toBeInTheDocument();
    vi.mocked(fetch).mockResolvedValueOnce(new Response(null, { status: 204 }));
    await userEvent.click(screen.getByRole("button", { name: "Çıkış yap" }));
    expect(await screen.findByRole("heading", { name: "Oturum açın" })).toBeInTheDocument();
  });

  it("ana menüde yedi başlık gösterir", async () => {
    renderAs("admin", ["machines.read", "audit.read", "users.manage"]);
    await screen.findByRole("heading", { name: "Hesabım" });
    const nav = screen.getByRole("navigation", { name: "Ana menü" });
    expect(within(nav).getAllByRole("link")).toHaveLength(7);
  });

  it("yönetim sayfalarını yalnızca yetkili kullanıcıya gösterir", async () => {
    renderAs("readonly", ["machines.read", "audit.read"], "/ayarlar/ajan");
    const nav = await screen.findByRole("navigation", { name: "Ayarlar" });
    expect(within(nav).getByRole("link", { name: "Ajan ayarları" })).toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Kullanıcılar" })).not.toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Active Directory" })).not.toBeInTheDocument();
  });

  it("admin tüm yönetim sayfalarını görür", async () => {
    renderAs("admin", ["machines.read", "audit.read", "users.manage", "ad.configure"], "/ayarlar/ajan");
    const nav = await screen.findByRole("navigation", { name: "Ayarlar" });
    expect(within(nav).getByRole("link", { name: "Kullanıcılar" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "Active Directory" })).toBeInTheDocument();
  });

  it("denetim kaydı Raporlar altında sekmedir", async () => {
    renderAs("readonly", ["machines.read", "audit.read"], "/raporlar");
    const tabs = await screen.findByRole("navigation", { name: "Raporlar" });
    expect(within(tabs).getByRole("link", { name: "Denetim Kaydı" })).toBeInTheDocument();
  });
});
