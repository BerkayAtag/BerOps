import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import i18n from "../i18n";
import { MachineTargetList } from "./MachineTargetList";
import type { Target } from "./MachinePicker";

const machine = (id: string, os_platform = "windows") => ({
  id,
  hostname: id.toUpperCase(),
  os_platform,
  online: true,
  logged_in_user: null,
  ip_addresses: [],
  last_seen_at: null,
});
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 });
let urls: string[];
let hold: ((r: Response) => void) | null;
let holding: boolean;
let chosen: Target[];

beforeEach(async () => {
  await i18n.changeLanguage("tr");
  urls = [];
  hold = null;
  holding = false;
  vi.stubGlobal("fetch", (url: string) => {
    urls.push(url);
    if (url.endsWith("/facets")) return Promise.resolve(json({ models: [{ value: "X1", count: 2 }] }));
    const params = new URLSearchParams(url.split("?")[1]);
    if (holding && params.get("page_size") === "500") return new Promise<Response>((r) => (hold = r));
    const items = params.get("q") ? [machine("b")] : [machine("a"), machine("mac", "darwin")];
    return Promise.resolve(json({ items, total: items.length }));
  });
});
afterEach(() => vi.unstubAllGlobals());

function Harness() {
  const [selected, setSelected] = useState<Target[]>([]);
  useEffect(() => {
    chosen = selected;
  }, [selected]);
  return <MachineTargetList selected={selected} onChange={setSelected} groups={[]} platform="windows" />;
}

it("filtreleri sunucuya iletir, seçimi korur ve uymayan platformu seçtirmez", async () => {
  const user = userEvent.setup();
  render(<Harness />);
  await user.click(await screen.findByRole("checkbox", { name: "A seç" }));
  expect(screen.getByRole("checkbox", { name: "MAC seç" })).toBeDisabled();
  await user.click(screen.getByRole("button", { name: "Çevrimdışı" }));
  await user.selectOptions(screen.getByRole("combobox", { name: "Model" }), "X1");
  await waitFor(() => expect(urls.at(-1)).toContain("online=false&model=X1"));
  await user.type(screen.getByRole("searchbox"), "b");
  await screen.findByRole("checkbox", { name: "B seç" });
  expect(screen.getByText("1 seçili makine bu sayfada görünmüyor")).toBeInTheDocument();
  expect(chosen.map((m) => m.id)).toEqual(["a"]);
  await user.click(screen.getByRole("button", { name: "Filtreleri temizle" }));
  expect(await screen.findByRole("checkbox", { name: "A seç" })).toBeChecked();
});

it("filtreye uyanların tümünü seçer ve uymayan platformu atlar", async () => {
  const user = userEvent.setup();
  render(<Harness />);
  await screen.findByRole("checkbox", { name: "A seç" });
  await user.click(screen.getByRole("button", { name: /makinenin tümünü seç/ }));
  await screen.findByText("Paket platformuna uymayan 1 makine seçilmedi.");
  expect(chosen.map((m) => m.id)).toEqual(["a"]);
});

it("filtre değişince süren toplu seçimin geç yanıtı yok sayılır", async () => {
  const user = userEvent.setup();
  render(<Harness />);
  await screen.findByRole("checkbox", { name: "A seç" });
  holding = true;
  await user.click(screen.getByRole("button", { name: /makinenin tümünü seç/ }));
  await user.click(screen.getByRole("button", { name: "Çevrimiçi" }));
  hold!(json({ items: [machine("late")], total: 1 }));
  await screen.findByRole("checkbox", { name: "A seç" });
  expect(chosen).toEqual([]);
  expect(screen.queryByText("Makineler seçiliyor…")).not.toBeInTheDocument();
});

it("toplu seçim sürerken çıkarılan makine geri eklenmez", async () => {
  const user = userEvent.setup();
  render(<Harness />);
  await user.click(await screen.findByRole("checkbox", { name: "A seç" }));
  holding = true;
  await user.click(screen.getByRole("button", { name: /makinenin tümünü seç/ }));
  await user.click(screen.getByRole("checkbox", { name: "A seç" }));
  hold!(json({ items: [machine("a"), machine("c")], total: 2 }));
  await waitFor(() => expect(chosen.map((m) => m.id)).toEqual(["c"]));
});
