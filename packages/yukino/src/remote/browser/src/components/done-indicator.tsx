import { CircleCheckIcon } from "lucide-react";
interface DoneIndicatorProps {
  elapsed: number;
}

export function DoneIndicator({ elapsed }: DoneIndicatorProps) {
  return (
    <div className="mt-1 mb-5 px-1">
      <span className="flex items-center gap-1.5 text-xs text-muted">
        <CircleCheckIcon className="size-3.5 text-success" aria-hidden="true" />
        Done in {elapsed.toFixed(1)}s
      </span>
    </div>
  );
}
