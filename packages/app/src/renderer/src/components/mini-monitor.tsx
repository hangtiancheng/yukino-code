import { sessionStatuses } from "@renderer/lib/session-status";
import { applyTheme } from "@renderer/lib/theme";
import type { MonitorApi, MonitorSnapshot } from "@shared/monitor";
import { Maximize2Icon, SnowflakeIcon, SquareIcon, XIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export function MiniMonitor({ api }: { api: MonitorApi }): React.JSX.Element {
  const { t } = useTranslation();

  const [snapshot, setSnapshot] = useState<MonitorSnapshot>();
  useEffect(() => {
    document.title = t("monitor.title");
  }, [t]);
  useEffect(() => {
    return api.subscribe((value) => {
      if (value) {
        applyTheme(value.dark);
      }
      setSnapshot(value);
    });
  }, [api]);
  const { label, dot } = snapshot
    ? sessionStatuses[snapshot.status]
    : { label: "monitor.connecting" as const, dot: "bg-muted-foreground" };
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
            title={t("monitor.show")}
            aria-label={t("monitor.show")}
            onClick={() => {
              api.showWorkspace();
            }}
          >
            <Maximize2Icon />
          </button>
          <button
            title={t("monitor.close")}
            aria-label={t("monitor.close")}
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
            {t(label)}
          </div>
          {snapshot ? (
            <div className="mt-1 flex gap-2 text-xs text-muted-foreground">
              <span className="truncate">
                {snapshot.model || t("monitor.noModel")}
              </span>
              {snapshot.queued ? (
                <span className="shrink-0">
                  {t("monitor.queued", { count: snapshot.queued })}
                </span>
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
            {t("monitor.review")}
          </button>
        ) : snapshot?.status === "working" ? (
          <button
            className="flex items-center gap-1.5 rounded-md bg-destructive/10 px-3 py-1.5 text-xs font-semibold text-destructive hover:bg-destructive/20"
            onClick={() => {
              api.stop();
            }}
          >
            <SquareIcon className="size-2.5 fill-current" />
            {t("common.stop")}
          </button>
        ) : null}
      </div>
    </main>
  );
}
