import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { afterEach, expect, it, vi } from "vitest";
import i18n from "../i18n";
import { RemediationPage } from "./RemediationPage";

vi.mock("../auth/AuthProvider", () => ({ useAuth: () => ({ can: () => true }) }));
afterEach(() => vi.unstubAllGlobals());

it.each(["app", "patch"])("Düzelt (%s) açık hedef seçimi olmadan göndermez", async (kind) => {
  await i18n.changeLanguage("tr");
  const user = userEvent.setup();
  const posts: unknown[] = [];
  vi.stubGlobal("confirm", () => true);
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    if (url.endsWith("/catalog/deploy")) posts.push(JSON.parse(String(init.body)));
    const items = url.endsWith("/needs")
      ? [
          {
            kind,
            id: "demo",
            name: "Demo",
            platform: "windows",
            machines: 4,
            versions: ["1"],
            cves: 1,
            severity: "Critical",
            max_risk: 80,
          },
        ]
      : url.endsWith("/groups")
        ? [{ id: "pilot", name: "Pilot grup" }]
        : [];
    return Response.json({ items, machines: 1 });
  });
  render(
    <MemoryRouter>
      <RemediationPage />
    </MemoryRouter>,
  );
  await user.click(await screen.findByRole("button", { name: "Düzelt" }));
  expect(posts).toHaveLength(0);
  const send = screen.getByRole("button", { name: "Hazırla ve gönder" });
  expect(send).toBeDisabled();
  await user.click(await screen.findByLabelText("Pilot grup"));
  await user.click(send);
  expect(posts).toEqual([
    expect.objectContaining({
      id: kind === "app" ? "demo" : "msu:demo",
      group_ids: ["pilot"],
      machine_ids: [],
      all_machines: false,
      update: kind === "app",
      respect_windows: true,
    }),
  ]);
});
