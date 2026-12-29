import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { it, expect, vi, afterEach } from "vitest";
import i18n from "../i18n";
import { BerAI } from "./BerAI";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
it("BerAI taslağı açık seçim olmadan aktarmıyor", async () => {
  await i18n.changeLanguage("tr");
  const apply = vi.fn();
  const user = userEvent.setup();
  const fetcher = vi.fn(async () =>
    Response.json({ text: "Öneri", draft: { shell: "cmd", code: "echo Merhaba" } }),
  );
  vi.stubGlobal("fetch", fetcher);
  const submit = vi.fn();
  render(
    <form onSubmit={submit}>
      <BerAI shell="cmd" onApply={apply} />
    </form>,
  );
  const dialog = document.querySelector("dialog")!;
  dialog.showModal = () => {
    dialog.open = true;
  };
  dialog.close = () => {
    dialog.open = false;
  };
  await user.click(screen.getByRole("button", { name: "BerAI" }));
  await user.type(screen.getByRole("textbox"), "Merhaba yaz");
  await user.click(screen.getByRole("button", { name: "Sor" }));
  await screen.findByText("echo Merhaba");
  expect(apply).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Editöre aktar" }));
  expect(apply).toHaveBeenCalledWith("echo Merhaba");
  expect(fetcher).toHaveBeenCalledOnce();
  expect(submit).not.toHaveBeenCalled();
});
