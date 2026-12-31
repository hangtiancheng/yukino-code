import { SquareTerminal } from "lucide-react";
import { cn } from "cn";

function LogoMark({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        "grid size-8 place-items-center rounded-[11px] bg-linear-to-br from-brand-500 to-brand-700 shadow-glow select-none dark:from-brand-400 dark:to-brand-600",
        className,
      )}
    >
      <SquareTerminal aria-hidden="true" className="size-4.5 text-white" />
    </span>
  );
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("flex items-center gap-2.5", className)}>
      <LogoMark />
      <span className="text-[17px] font-bold tracking-[-0.03em] text-foreground">
        Yukino
      </span>
    </span>
  );
}
