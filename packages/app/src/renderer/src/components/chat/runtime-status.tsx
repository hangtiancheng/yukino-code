import { cn } from "cn";
import {
  CheckIcon,
  CircleIcon,
  LoaderCircleIcon,
  PauseIcon,
  XIcon,
} from "lucide-react";

const labels: Record<string, string> = {
  pending: "Pending",
  in_progress: "In progress",
  running: "Running",
  active: "Active",
  completed: "Completed",
  complete: "Completed",
  done: "Done",
  failed: "Failed",
  blocked: "Blocked",
  idle: "Idle",
  stopped: "Stopped",
  cancelled: "Cancelled",
  killed: "Stopped",
  paused: "Paused",
  error: "Error",
  aborted: "Aborted",
  incomplete: "Incomplete",
  budget_limited: "Budget exhausted",
  max_turns: "Turn limit reached",
};

export function RuntimeStatus({
  status,
  className,
}: {
  status: string;
  className?: string;
}): React.JSX.Element {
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
      {labels[status] ?? status}
    </span>
  );
}
