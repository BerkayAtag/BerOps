import { it, expect } from "vitest";
import { promptProblem, safePrompt } from "./prompt";
it("şablondan zorlamayı devralmaz", () => {
  expect(
    safePrompt("restart", { operation: "restart", message: "test", seconds: 60, force: true }).force,
  ).toBe(false);
  expect(() => safePrompt("notice", { operation: "restart", message: "test" })).toThrow();
  expect(() =>
    safePrompt("deploy_package", { operation: "deploy_package", seconds: 9, message: "test" }),
  ).toThrow();
});
it("sunucunun reddettiği karakterleri yakalar", () => {
  const check = (message: string) => promptProblem({ operation: "notice", message }, 0);
  expect(check("bir\r\niki")).toBeNull();
  for (const bad of ["\t", "\u0000", "\u0085", "\u200b", "\u200d", "\ufeff"])
    expect(check(`a${bad}b`)).toBe("characters");
});
