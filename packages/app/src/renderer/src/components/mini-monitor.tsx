import { sessionStatuses } from "@renderer/lib/session-status";
import { applyTheme } from "@renderer/lib/theme";
import type { MonitorApi, MonitorSnapshot } from "@shared/monitor";
import { Maximize2Icon, SnowflakeIcon, SquareIcon, XIcon } from "lucide-react";
import { useEffect, useState } from "react";

export function MiniMonitor({ api }: { api: MonitorApi }): React.JSX.Element {
  const [snapshot, setSnapshot] = useState<MonitorSnapshot>();
  useEffect(() => {
    document.title = "Yukino · Mini monitor";
    return api.subscribe((value) => {
      if (value) {
        applyTheme(value.dark);
      }
      setSnapshot(value);
    });
  }, [api]);
  const { label, dot } = snapshot
    ? sessionStatuses[snapshot.status]
    : { label: "Connecting…", dot: "bg-muted-foreground" };
  return (
    <main
      className="window-frame flex h-full flex-col bg-card"
      data-window-mode="normal"
    >
      <header className="window-titlebar">
        <div className="flex min-w-0 items-center gap-2 pl-1 text-xs font-semibold">
          <SnowflakeIcon className="size-4 shrink-0 text-primary" />
          <span className="truncate">{snapshot?.project ?? "Yukino"}</span>
        </div>
        <div className="window-controls">
          <button
            title="Show workspace"
            aria-label="Show workspace"
            onClick={() => {
              api.showWorkspace();
            }}
          >
            <Maximize2Icon />
          </button>
          <button
            title="Close monitor"
            aria-label="Close monitor"
            className="window-close"
            onClick={() => {
              api.close();
            }}
          >
            <XIcon />
          </button>
        </div>
      </header>
      <div className="flex min-w-0 flex-1 items-center justify-between gap-2 px-4">
        <div className="min-w-0">
          <div
            role="status"
            className="flex items-center gap-2 text-sm font-semibold"
          >
            <span
              className={`size-2 shrink-0 rounded-full motion-reduce:animate-none ${dot}`}
            />
            {label}
          </div>
          {snapshot ? (
            <div className="mt-1 flex gap-2 text-xs text-muted-foreground">
              <span className="truncate">
                {snapshot.model || "No model selected"}
              </span>
              {snapshot.queued ? (
                <span className="shrink-0">{snapshot.queued} queued</span>
              ) : null}
            </div>
          ) : null}
        </div>
        {snapshot?.status === "awaiting" ? (
          <button
            className="rounded-md bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground"
            onClick={() => {
              api.showWorkspace();
            }}
          >
            Review
          </button>
        ) : snapshot?.status === "working" ? (
          <button
            className="flex items-center gap-1.5 rounded-md bg-destructive/10 px-3 py-1.5 text-xs font-semibold text-destructive hover:bg-destructive/20"
            onClick={() => {
              api.stop();
            }}
          >
            <SquareIcon className="size-2.5 fill-current" />
            Stop
          </button>
        ) : null}
      </div>
    </main>
  );
}
