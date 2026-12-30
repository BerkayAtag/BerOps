export type Prompt = {
  operation: "notice" | "restart" | "deploy_package";
  message: string;
  seconds?: number;
  deferrals?: number;
  defer_minutes?: number;
  force?: boolean;
};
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
  if (
    operation === "deploy_package" &&
    seconds >= 10 &&
    seconds <= 3600 &&
    !deferrals &&
    !defer_minutes &&
    !p.force
  )
    return { operation, message, seconds };
  if (
    operation === "restart" &&
    seconds >= 60 &&
    seconds <= 3600 &&
    deferrals >= 0 &&
    deferrals <= 5 &&
    (deferrals ? defer_minutes >= 1 && defer_minutes <= 240 : !defer_minutes)
  )
    return { operation, message, seconds, deferrals, defer_minutes, force: false };
  throw Error();
}
