import { statusLabel } from "@shared/i18n";
import { cn } from "cn";
import {
  CheckIcon,
  CircleIcon,
  LoaderCircleIcon,
  PauseIcon,
  XIcon,
} from "lucide-react";
import { useTranslation } from "react-i18next";

export function RuntimeStatus({
  status,
  className,
}: {
  status: string;
  className?: string;
}): React.JSX.Element {
  const { t } = useTranslation();
  const active = ["active", "running", "in_progress"].includes(status);
  const done = ["completed", "complete", "done"].includes(status);
  const failed = ["failed", "error", "blocked", "budget_limited"].includes(
    status,
  );
  const Icon = active
    ? LoaderCircleIcon
    : done
      ? CheckIcon
      : failed
        ? XIcon
        : status === "paused"
          ? PauseIcon
          : CircleIcon;
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-1 rounded-[5px] bg-muted px-1.5 py-[3px] text-[9px] font-normal whitespace-nowrap text-muted-foreground [&>svg]:size-2.5",
        active && "bg-secondary text-accent-foreground",
        done &&
          "bg-[color-mix(in_srgb,var(--success)_10%,transparent)] text-success",
        failed &&
          "bg-[color-mix(in_srgb,var(--destructive)_10%,transparent)] text-destructive",
        className,
      )}
    >
      <Icon className={active ? "animate-spin" : ""} />
      {statusLabel(t, status)}
    </span>
  );
}
