import type { ComponentProps } from "react";
import { cn } from "cn";

export function Card({
  className,
  interactive = false,
  ...props
}: ComponentProps<"div"> & { interactive?: boolean }) {
  return (
    <div
      data-slot="card"
      className={cn(
        "group/card overflow-hidden rounded-2xl border border-border bg-card shadow-soft dark:shadow-none",
        interactive &&
          "transition-all duration-300 hover:border-brand-500/40 hover:shadow-card motion-safe:hover:-translate-y-0.5 dark:hover:border-white/20 dark:hover:bg-white/5",
        className,
      )}
      {...props}
    />
  );
}
