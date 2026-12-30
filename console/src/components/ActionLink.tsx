import type { ComponentProps } from "react";
import { Link } from "react-router";
import { useActionWindows } from "./windowContext";

/** Aksiyon formunu bulunulan sayfadan ayrılmadan pencerede açar; yeni sekmede açma davranışı korunur. */
export function ActionLink({ to, onClick, ...props }: ComponentProps<typeof Link> & { to: string }) {
  const windows = useActionWindows();
  return (
    <Link
      {...props}
      to={to}
      onClick={(e) => {
        e.stopPropagation();
        onClick?.(e);
        if (!windows || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        windows.open(to.split("?")[1] ?? "");
      }}
    />
  );
}
