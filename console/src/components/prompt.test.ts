import { it, expect } from "vitest";
import { safePrompt } from "./prompt";
it("şablondan zorlamayı devralmaz", () => {
  expect(
    safePrompt("restart", { operation: "restart", message: "test", seconds: 60, force: true }).force,
  ).toBe(false);
  expect(() => safePrompt("notice", { operation: "restart", message: "test" })).toThrow();
  expect(() =>
    safePrompt("deploy_package", { operation: "deploy_package", seconds: 9, message: "test" }),
  ).toThrow();
});
