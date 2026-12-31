import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import i18n from "../i18n";
import { PackagePrompt } from "./PromptFields";
import { promptProblem, safePrompt, type Prompt } from "./prompt";

vi.mock("../auth/AuthProvider", () => ({ useAuth: () => ({ can: () => true }) }));

const install: Prompt = { operation: "deploy_package", message: "Kurulum", seconds: 300 };

beforeEach(async () => {
  await i18n.changeLanguage("tr");
});

function Host({ onEdit }: { onEdit: (p?: Prompt) => void }) {
  const [p, setP] = useState<Prompt | undefined>(install);
  return (
    <PackagePrompt
      value={p}
      edit={(next) => {
        setP(next);
        onEdit(next);
      }}
      expiresHours={24}
    />
  );
}

it("kurulumda erteleme hakkı verilir ve önizlemede görünür", () => {
  const onEdit = vi.fn();
  render(<Host onEdit={onEdit} />);
  const minutes = () => screen.queryByRole("spinbutton", { name: "Her erteleme (dakika)" });
  expect(minutes()).toBeNull();
  expect(screen.queryByText(/^Ertele \(/)).toBeNull();
  const limit = screen.getByRole("spinbutton", { name: "Erteleme hakkı (0–5)" });
  fireEvent.change(limit, { target: { value: "3" } });
  expect(onEdit).toHaveBeenLastCalledWith({ ...install, deferrals: 3, defer_minutes: 15 });
  expect(minutes()).toHaveValue(15);
  expect(screen.getByText("Ertele (3 hak)")).toBeInTheDocument();
  // Zorlama yalnızca yeniden başlatmada sunulur.
  expect(screen.queryByRole("checkbox")).toBeNull();
  fireEvent.change(limit, { target: { value: "0" } });
  expect(onEdit).toHaveBeenLastCalledWith({ ...install, deferrals: 0, defer_minutes: 0 });
  expect(screen.queryByText(/^Ertele \(/)).toBeNull();
});

it("kurulum erteleme sınırları sunucuyla aynıdır", () => {
  expect(promptProblem({ ...install, deferrals: 6, defer_minutes: 15 }, 24)).toBe("deferrals");
  expect(promptProblem({ ...install, deferrals: 1, defer_minutes: 241 }, 24)).toBe("minutes");
  expect(promptProblem({ ...install, deferrals: 5, defer_minutes: 240 }, 20)).toBe("window");
  expect(promptProblem({ ...install, deferrals: 5, defer_minutes: 240 }, 24)).toBeNull();
  const p = { ...install, deferrals: 2, defer_minutes: 30 };
  expect(safePrompt("deploy_package", p)).toEqual(p);
  expect(() => safePrompt("deploy_package", { ...p, defer_minutes: 0 })).toThrow();
  expect(() => safePrompt("deploy_package", { ...p, force: true })).toThrow();
});
