import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { App } from "../App";
import { AuthProvider } from "../auth/AuthProvider";
import i18n from "../i18n";
import { mockMatchMedia } from "../test/matchMedia";
import { ThemeProvider } from "../theme/ThemeProvider";

const json = (body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { headers: { "Content-Type": "application/json" } }));

function show(action: object, status: string) {
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      if (url.endsWith("/auth/me"))
        return json({
          user: { id: "u", username: "test", role: "admin", source: "local" },
          permissions: ["actions.run_command", "actions.deploy_package", "machines.read"],
          csrf_token: "c",
        });
      if (url.endsWith("/actions/a1"))
        return json({
          action: {
            id: "a1",
            name: "Pilot",
            status: "completed",
            shell: "",
            command: "",
            counts: {},
            ...action,
          },
          targets: [{ machine_id: "m", hostname: "PC1", status, exit_code: 3010, output: "" }],
        });
      return json({ items: [], total: 0 });
    }),
  );
  render(
    <MemoryRouter initialEntries={["/aksiyonlar/a1"]}>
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

it.each([
  ["succeeded", true],
  ["failed", false],
  ["pending", false],
])("3010 ipucu yalnız başarılı hedefte görünür: %s", async (status, shown) => {
  show({ kind: "deploy_package" }, status);
  expect(await screen.findByText("PC1")).toBeInTheDocument();
  expect(screen.queryByText(i18n.t("bundle.restartHint")) !== null).toBe(shown);
});

it.each([
  ["cmd", true],
  ["bash", false],
])("yeniden gönder yalnız desteklenen kabukta görünür: %s", async (shell, shown) => {
  show({ kind: "run_command", shell }, "succeeded");
  expect(await screen.findByText("PC1")).toBeInTheDocument();
  expect(screen.queryByRole("link", { name: i18n.t("bundle.resubmit") }) !== null).toBe(shown);
});
