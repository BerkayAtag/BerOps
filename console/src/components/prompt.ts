export type Prompt = {
  operation: "notice" | "restart" | "deploy_package";
  message: string;
  seconds?: number;
  deferrals?: number;
  defer_minutes?: number;
  force?: boolean;
};
/** Sunucudaki Prompt.Window ile aynı hesap: tüm geri sayımlar ve ertelemeler (saniye). */
export function promptWindow(p: Prompt): number {
  const { seconds = 0, deferrals = 0, defer_minutes = 0 } = p;
  return (seconds + 30) * (1 + deferrals) + 60 * deferrals * defer_minutes;
}

export type PromptProblem = "message" | "characters" | "seconds" | "deferrals" | "minutes" | "window";

/** Sunucunun reddedeceği ilk sorunu döndürür. expiresHours 0 ise süre çakışması denetlenmez. */
export function promptProblem(p: Prompt, expiresHours: number): PromptProblem | null {
  const { operation, message, seconds = 0, deferrals = 0, defer_minutes = 0 } = p;
  const within = (v: number, min: number, max: number) => Number.isInteger(v) && v >= min && v <= max;
  if (!message.trim() || [...message].length > 500) return "message";
  // shared/protocol/prompt.go Valid ile aynı: satır sonu dışındaki denetim ve biçim karakterleri reddedilir.
  if (/[\p{Cc}\p{Cf}]/u.test(message.replace(/[\n\r]/g, ""))) return "characters";
  if (operation !== "notice" && !within(seconds, operation === "restart" ? 60 : 10, 3600)) return "seconds";
  if (operation !== "notice") {
    if (!within(deferrals, 0, 5)) return "deferrals";
    if (deferrals && !within(defer_minutes, 1, 240)) return "minutes";
  }
  if (expiresHours > 0 && promptWindow(p) >= expiresHours * 3600) return "window";
  return null;
}

export function safePrompt(kind: string, p: Prompt): Prompt {
  const { operation, message, seconds = 0, deferrals = 0, defer_minutes = 0 } = p;
  if (
    kind !== operation ||
    typeof message !== "string" ||
    !message.trim() ||
    [...message].length > 500 ||
    ![seconds, deferrals, defer_minutes].every(Number.isInteger)
  )
    throw Error();
  if (operation === "notice" && !seconds && !deferrals && !defer_minutes && !p.force)
    return { operation, message };
  const deferOk =
    deferrals >= 0 &&
    deferrals <= 5 &&
    (deferrals ? defer_minutes >= 1 && defer_minutes <= 240 : !defer_minutes);
  if (operation === "deploy_package" && seconds >= 10 && seconds <= 3600 && deferOk && !p.force)
    return { operation, message, seconds, ...(deferrals ? { deferrals, defer_minutes } : {}) };
  if (operation === "restart" && seconds >= 60 && seconds <= 3600 && deferOk)
    return { operation, message, seconds, deferrals, defer_minutes, force: false };
  throw Error();
}

export const restartStep = () => ({
  kind: "restart" as const,
  prompt: {
    operation: "restart" as const,
    seconds: 300,
    deferrals: 1,
    defer_minutes: 15,
    message: "",
  },
});
