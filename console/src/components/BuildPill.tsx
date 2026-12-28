import { useTranslation } from "react-i18next";
import type { PackageBuild } from "../api/client";

/** Paketin sunucudaki hazırlanma durumu. */
export function BuildPill({ build }: { build: PackageBuild }) {
  const { t } = useTranslation();
  const tone = {
    queued: "pill-muted",
    running: "pill-info",
    ready: "pill-success",
    failed: "pill-danger",
  }[build.status];
  return (
    <span className={`pill ${tone}`} title={build.error || undefined}>
      {t(`catalog.build.${build.status}`)}
      {build.status === "running" && build.progress > 0 && ` %${build.progress}`}
    </span>
  );
}
