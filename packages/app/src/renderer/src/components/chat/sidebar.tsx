import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import { ChoiceSelect } from "@renderer/components/ui/select";
import {
  shortcutKeys,
  shortcutLabel,
} from "@renderer/lib/application-shortcuts";
import { folderName } from "@renderer/lib/utils";
import type { SessionSummary } from "@shared/ipc-types";
import { cn } from "cn";
import type { TFunction } from "i18next";
import {
  MessageSquareIcon,
  PanelLeftIcon,
  PlusIcon,
  SearchIcon,
} from "lucide-react";
import { memo, useDeferredValue, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

const SESSION_WIDTH_KEY = "yukino.session-sidebar-width";
const DEFAULT_SESSION_WIDTH = 244;
const MIN_SESSION_WIDTH = 200;
const MAX_SESSION_WIDTH = 420;

function getMaxSessionWidth(): number {
  return Math.max(0, Math.min(MAX_SESSION_WIDTH, window.innerWidth - 48));
}

function sessionTime(session: SessionSummary): number {
  return session.lastUserMessageTime ?? session.modTime;
}
function relativeTime(t: TFunction, timestamp: number): string {
  const minutes = Math.max(0, Math.floor((Date.now() - timestamp) / 60000));
  if (minutes < 1) {
    return t("sidebar.now");
  }
  if (minutes < 60) {
    return t("sidebar.minutes", { count: minutes });
  }
  if (minutes < 1440) {
    return t("sidebar.hours", { count: Math.floor(minutes / 60) });
  }
  return t("sidebar.days", { count: Math.floor(minutes / 1440) });
}

export const Sidebar = memo(function Sidebar({
  open,
  sessions,
  activeSessionId,
  currentProjectKey,
  onResumeSession,
  onClose,
  onNewSession,
  disabled,
  canStartNewSession,
}: {
  open: boolean;
  sessions: SessionSummary[] | null;
  activeSessionId: string | null;
  currentProjectKey: string | null;
  onResumeSession: (sessionId: string, cwd?: string) => void;
  onClose: () => void;
  onNewSession: () => void;
  disabled: boolean;
  canStartNewSession: boolean;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [search, setSearch] = useState("");
  const [scope, setScope] = useState<"all" | "project" | "archived">("all");
  const [width, setWidth] = useState(() => {
    const stored = Number(localStorage.getItem(SESSION_WIDTH_KEY));
    return stored >= MIN_SESSION_WIDTH && stored <= MAX_SESSION_WIDTH
      ? stored
      : DEFAULT_SESSION_WIDTH;
  });
  const [maxWidth, setMaxWidth] = useState(getMaxSessionWidth);
  const [resizing, setResizing] = useState(false);
  const drag = useRef<{ x: number; width: number } | null>(null);
  const minWidth = Math.min(MIN_SESSION_WIDTH, maxWidth);
  const visibleWidth = Math.min(width, maxWidth);

  useEffect(() => {
    const onResize = (): void => {
      setMaxWidth(getMaxSessionWidth());
    };
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
    };
  }, []);

  useEffect(() => {
    if (!resizing) {
      localStorage.setItem(SESSION_WIDTH_KEY, String(width));
    }
  }, [resizing, width]);

  const resizeTo = (next: number): void => {
    const bounded = Math.max(minWidth, Math.min(maxWidth, next));
    if (bounded !== visibleWidth) {
      setWidth(bounded);
    }
  };

  const query = useDeferredValue(search).trim().toLowerCase();
  const scoped = (open ? (sessions ?? []) : []).filter((session) =>
    scope === "archived"
      ? session.archived
      : !session.archived &&
        (scope === "all" || session.projectKey === currentProjectKey),
  );
  const visible = scoped.filter((session) =>
    `${session.firstMessage} ${session.cwd} ${session.tags.join(" ")}`
      .toLowerCase()
      .includes(query),
  );
  const day = new Date();
  const today = day.setHours(0, 0, 0, 0);
  const yesterday = day.setDate(day.getDate() - 1);
  const groups = [
    {
      label: t("sidebar.today"),
      items: visible.filter((session) => sessionTime(session) >= today),
    },
    {
      label: t("sidebar.yesterday"),
      items: visible.filter(
        (session) =>
          sessionTime(session) < today && sessionTime(session) >= yesterday,
      ),
    },
    {
      label: t("sidebar.earlier"),
      items: visible.filter((session) => sessionTime(session) < yesterday),
    },
  ];
  return (
    <aside
      id="session-navigation"
      className={cn(
        "relative flex h-full shrink-0 flex-col overflow-hidden bg-sidebar",
        !resizing &&
          "transition-[width,opacity] duration-200 motion-reduce:transition-none",
        open
          ? "opacity-100 max-[1000px]:absolute max-[1000px]:z-40 max-[1000px]:shadow-(--dialog-shadow)"
          : "opacity-0",
      )}
      style={{ width: open ? visibleWidth : 0 }}
      aria-label={t("sidebar.navigation")}
      aria-hidden={!open}
      inert={!open}
    >
      <div className="flex h-12 shrink-0 items-center gap-2 px-3.5">
        <h2 className="text-sm font-semibold tracking-tight">
          {t("sidebar.sessions")}
        </h2>
        <Button
          variant="ghost"
          size="icon-sm"
          className="ml-auto"
          onClick={onClose}
          aria-label={t("sidebar.collapse")}
          aria-keyshortcuts={shortcutKeys("toggleSidebar")}
          title={`${t("sidebar.collapse")} · ${shortcutLabel("toggleSidebar")}`}
        >
          <PanelLeftIcon />
        </Button>
      </div>
      <div className="px-3.5 pt-1 pb-4">
        <Button
          className="h-8.5 w-full justify-start rounded-xl px-3"
          disabled={!canStartNewSession}
          onClick={onNewSession}
          aria-keyshortcuts={shortcutKeys("newSession")}
        >
          <PlusIcon />
          {t("actions.newSession")}
          <kbd
            aria-hidden="true"
            className="ml-auto shrink-0 rounded border border-current/10 px-1.5 py-0.5 text-[10px] font-normal opacity-70"
          >
            {shortcutLabel("newSession")}
          </kbd>
        </Button>
      </div>
      <div className="flex min-w-0 items-center justify-between gap-2 px-3.5 text-[11px] text-muted-foreground">
        <ChoiceSelect
          label={t("sidebar.scope")}
          value={scope}
          onValueChange={setScope}
          compact
          className="min-w-0 flex-1"
          options={[
            { value: "all", label: t("sidebar.all") },
            { value: "project", label: t("sidebar.current") },
            { value: "archived", label: t("sidebar.archived") },
          ]}
        />
      </div>
      <div className="mx-3.5 mt-2 mb-2 flex items-center gap-1.5 rounded-xl border border-border/75 bg-surface px-2.5 text-muted-foreground focus-within:border-ring/60">
        <SearchIcon className="size-3.25 shrink-0" />
        <Input
          className="h-7.5 min-w-0 border-0 bg-transparent px-1 py-0 text-xs shadow-none placeholder:text-muted-foreground focus-visible:ring-0 focus-visible:outline-none md:text-xs"
          aria-label={t("sidebar.search")}
          placeholder={t("sidebar.placeholder")}
          value={search}
          onChange={(event) => {
            setSearch(event.target.value);
          }}
        />
      </div>
      <div className="mr-2 min-h-0 flex-1 overflow-y-auto pr-1 pb-4 pl-3">
        {sessions === null ? (
          <p
            role="status"
            className="py-8 text-center text-[11px] text-muted-foreground"
          >
            {t("sidebar.loading")}
          </p>
        ) : !visible.length ? (
          <p className="py-8 text-center text-[11px] text-muted-foreground">
            {search
              ? t("sidebar.noResults")
              : scope === "archived"
                ? t("sidebar.noArchived")
                : t("sidebar.empty")}
          </p>
        ) : (
          groups.map((group) =>
            group.items.length ? (
              <div key={group.label}>
                <h3 className="px-2.5 pt-3 pb-1.5 text-[11px] font-medium text-muted-foreground">
                  {group.label}
                </h3>
                <ul>
                  {group.items.map((session) => {
                    const active =
                      session.id === activeSessionId &&
                      session.projectKey === currentProjectKey;
                    const foreign =
                      currentProjectKey !== null &&
                      session.projectKey !== currentProjectKey;
                    return (
                      <li key={`${session.projectKey}/${session.id}`}>
                        <button
                          type="button"
                          className="session-row"
                          aria-current={active ? "page" : undefined}
                          disabled={disabled}
                          onClick={() => {
                            onResumeSession(session.id, session.cwd);
                          }}
                          title={session.cwd}
                        >
                          <MessageSquareIcon
                            className={cn(
                              "mt-0.5 size-3.5 shrink-0",
                              active
                                ? "text-accent-foreground"
                                : "text-muted-foreground",
                            )}
                          />
                          <span className="min-w-0 flex-1">
                            <strong className="block truncate text-[13px] font-medium">
                              {session.firstMessage || t("actions.newSession")}
                            </strong>
                            <small className="block truncate pt-1 text-[11px] text-muted-foreground">
                              {foreign ? `${folderName(session.cwd)} · ` : ""}
                              {relativeTime(t, sessionTime(session))}
                            </small>
                            {session.tags.length ? (
                              <small
                                className="block truncate pt-1 text-[10px] text-accent-foreground"
                                title={session.tags.join(", ")}
                              >
                                {session.tags.join(" · ")}
                              </small>
                            ) : null}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ) : null,
          )
        )}
      </div>
      <div
        role="separator"
        aria-label={t("sidebar.resize")}
        aria-controls="session-navigation"
        aria-orientation="vertical"
        aria-valuemin={minWidth}
        aria-valuemax={maxWidth}
        aria-valuenow={visibleWidth}
        aria-valuetext={t("sidebar.width", { width: visibleWidth })}
        tabIndex={0}
        className="workspace-divider session-divider"
        data-separator={resizing ? "active" : undefined}
        onPointerDown={(event) => {
          if (!open || event.button !== 0 || drag.current) {
            return;
          }
          event.currentTarget.setPointerCapture(event.pointerId);
          drag.current = { x: event.clientX, width: visibleWidth };
          setResizing(true);
        }}
        onPointerMove={(event) => {
          if (
            open &&
            drag.current &&
            event.currentTarget.hasPointerCapture(event.pointerId)
          ) {
            resizeTo(drag.current.width + event.clientX - drag.current.x);
          }
        }}
        onLostPointerCapture={() => {
          drag.current = null;
          setResizing(false);
        }}
        onKeyDown={(event) => {
          switch (event.key) {
            case "ArrowLeft":
              resizeTo(visibleWidth - 16);
              break;
            case "ArrowRight":
              resizeTo(visibleWidth + 16);
              break;
            case "Home":
              resizeTo(minWidth);
              break;
            case "End":
              resizeTo(maxWidth);
              break;
            default:
              return;
          }
          event.preventDefault();
        }}
      />
    </aside>
  );
});
