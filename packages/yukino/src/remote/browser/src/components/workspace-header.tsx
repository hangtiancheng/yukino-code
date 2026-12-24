import { Popover } from "@base-ui/react/popover";
import {
  ChevronDownIcon,
  FolderIcon,
  HistoryIcon,
  MoonIcon,
  SunIcon,
  UsersIcon,
} from "lucide-react";

import { Button } from "#/components/ui/button.js";
import { REMOTE_AUTH_STATUS } from "#/constants.js";
import type { ConnectionStatus } from "#/types.js";

interface WorkspaceHeaderProps {
  cwd: string;
  session: string;
  connection: ConnectionStatus;
  theme: "light" | "dark";
  agentCount: number;
  onOpenActivity: () => void;
  onResume: () => void;
  onToggleTheme: () => void;
}

export function WorkspaceHeader({
  cwd,
  session,
  connection,
  theme,
  agentCount,
  onOpenActivity,
  onResume,
  onToggleTheme,
}: WorkspaceHeaderProps) {
  const connected = connection === "connected";
  const switchTheme = `Switch to ${theme === "dark" ? "light" : "dark"} theme`;
  return (
    <header className="flex h-14 shrink-0 items-center gap-1 border-b border-border/60 bg-panel/60 px-3 sm:h-16 sm:gap-2 sm:px-6">
      <div className="flex shrink-0 items-center gap-1.5 font-semibold tracking-tight text-bright sm:text-lg">
        <span className="brand-mark size-8" aria-hidden="true" />
        <span className="max-xs:sr-only">Yukino</span>
      </div>
      {cwd && (
        <>
          <span aria-hidden="true" className="mx-1 text-rule sm:mx-2">
            /
          </span>
          <Popover.Root>
            <Popover.Trigger
              render={
                <Button
                  variant="ghost"
                  size="lg"
                  className="min-w-0 shrink px-1 text-[13px] sm:px-2"
                />
              }
            >
              <FolderIcon className="hidden text-muted sm:block" />
              <span className="truncate">
                {cwd.split(/[\\/]/u).filter(Boolean).at(-1) || cwd}
              </span>
              <ChevronDownIcon className="size-3.5 text-muted" />
            </Popover.Trigger>
            <Popover.Portal>
              <Popover.Positioner align="start" sideOffset={8} className="z-20">
                <Popover.Popup className="w-80 max-w-[calc(100vw-2rem)] rounded-xl border border-border bg-panel p-4 text-sm text-foreground shadow-xl outline-none">
                  <Popover.Title className="font-semibold">
                    Workspace
                  </Popover.Title>
                  <p className="mt-1 font-mono text-xs leading-relaxed break-all">
                    {cwd}
                  </p>
                  {session && (
                    <p className="mt-3 border-t border-border pt-3 text-xs text-muted">
                      Session{" "}
                      <span className="font-mono break-all">{session}</span>
                    </p>
                  )}
                </Popover.Popup>
              </Popover.Positioner>
            </Popover.Portal>
          </Popover.Root>
        </>
      )}
      <div
        role="status"
        className="mr-1 ml-auto flex shrink-0 items-center gap-2 px-1 text-xs text-muted sm:mr-2"
      >
        <span
          aria-hidden="true"
          className={`size-2 rounded-full ${connected ? "bg-success" : connection === "unauthorized" ? "bg-error" : "animate-pulse bg-warning"}`}
        />
        <span
          className={connected ? "capitalize max-xs:sr-only" : "capitalize"}
        >
          {connection === "unauthorized" ? REMOTE_AUTH_STATUS : connection}
        </span>
      </div>
      {agentCount > 0 && (
        <Button
          variant="ghost"
          size="lg"
          onClick={onOpenActivity}
          title="Agents and background tasks"
          aria-label={`${String(agentCount)} agents`}
          className="px-2 text-accent"
        >
          <UsersIcon />
          {agentCount}
        </Button>
      )}
      {session && (
        <Button
          variant="ghost"
          size="icon-lg"
          onClick={onResume}
          disabled={!connected}
          title="Resume a session"
          aria-label="Resume a session"
        >
          <HistoryIcon className="size-[18px]" />
        </Button>
      )}
      <Button
        variant="ghost"
        size="icon-lg"
        onClick={onToggleTheme}
        title={switchTheme}
        aria-label={switchTheme}
      >
        {theme === "dark" ? (
          <SunIcon className="size-[18px]" />
        ) : (
          <MoonIcon className="size-[18px]" />
        )}
      </Button>
    </header>
  );
}
