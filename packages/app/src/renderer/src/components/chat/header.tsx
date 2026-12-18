import { Button } from "@renderer/components/ui/button";
import {
  shortcutKeys,
  shortcutLabel,
} from "@renderer/lib/application-shortcuts";
import { sessionStatuses } from "@renderer/lib/session-status";
import { folderName } from "@renderer/lib/utils";
import type { InitState } from "@shared/ipc-types";
import {
  BoxesIcon,
  ChevronDownIcon,
  Code2Icon,
  FilesIcon,
  FolderOpenIcon,
  PanelLeftIcon,
  PictureInPicture2Icon,
  Settings2Icon,
  SearchIcon,
  ChevronRightIcon,
} from "lucide-react";
import { memo } from "react";

export const Header = memo(function Header({
  init,
  sidebarOpen,
  editorOpen,
  workspaceMode,
  streaming,
  onToggleSidebar,
  onOpenWorkspace,
  onChooseFolder,
  onOpenSettings,
  onOpenRuntime,
  onOpenCommands,
  sessionTitle,
  sessionStatus,
}: {
  init: InitState | null;
  sidebarOpen: boolean;
  editorOpen: boolean;
  workspaceMode: "git" | "files" | null;
  streaming: boolean;
  onToggleSidebar: () => void;
  onOpenWorkspace: () => void;
  onChooseFolder: () => void;
  onOpenSettings: () => void;
  onOpenRuntime: () => void;
  onOpenCommands: () => void;
  sessionTitle: string;
  sessionStatus: keyof typeof sessionStatuses;
}): React.JSX.Element {
  const cwd = init?.cwd;
  const { label, dot } = sessionStatuses[sessionStatus];
  return (
    <header className="flex h-12 min-w-0 shrink-0 items-center gap-2 border-b border-border/70 bg-card px-2.5 sm:px-4">
      {!sidebarOpen ? (
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label="Show sessions"
          aria-keyshortcuts={shortcutKeys("toggleSidebar")}
          title={`Show sessions · ${shortcutLabel("toggleSidebar")}`}
          onClick={onToggleSidebar}
        >
          <PanelLeftIcon />
        </Button>
      ) : null}
      <button
        className="project-picker"
        aria-keyshortcuts={shortcutKeys("openProject")}
        title={`${cwd ?? "Open project"} · ${shortcutLabel("openProject")}`}
        disabled={streaming}
        onClick={onChooseFolder}
      >
        <FolderOpenIcon className="size-3.75 shrink-0 text-accent-foreground" />
        <span className="truncate">
          {cwd ? folderName(cwd) : "Open project"}
        </span>
        <ChevronDownIcon className="size-3 shrink-0 text-muted-foreground" />
      </button>
      <ChevronRightIcon className="size-3 shrink-0 text-input" />
      <span
        className="min-w-0 flex-1 truncate text-[13px] text-muted-foreground"
        title={sessionTitle}
      >
        {sessionTitle}
      </span>
      <span
        role="status"
        title={label}
        className="inline-flex shrink-0 items-center gap-1.5 px-1 text-[11px] text-muted-foreground"
      >
        <span
          aria-hidden="true"
          className={`size-1.5 shrink-0 rounded-full ${dot}`}
        />
        <span className="max-[800px]:sr-only">{label}</span>
      </span>

      <div className="flex shrink-0 items-center gap-0.5 sm:gap-1">
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={onOpenCommands}
          aria-label="Command center"
          aria-keyshortcuts={shortcutKeys("commandCenter")}
          title={`Command center · ${shortcutLabel("commandCenter")}`}
        >
          <SearchIcon />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={() => {
            onOpenRuntime();
          }}
          disabled={!init?.ok}
          aria-label="Agent workbench"
          title="Tasks and capabilities"
        >
          <BoxesIcon />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={() => {
            window.electronApi.openMonitor();
          }}
          aria-label="Mini monitor"
          aria-keyshortcuts={shortcutKeys("openMonitor")}
          title={`Mini monitor · ${shortcutLabel("openMonitor")}`}
        >
          <PictureInPicture2Icon />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={onOpenSettings}
          aria-label="Settings"
          aria-keyshortcuts={shortcutKeys("settings")}
          title={`Settings · ${shortcutLabel("settings")}`}
        >
          <Settings2Icon />
        </Button>
        {workspaceMode ? (
          <>
            <span className="mx-1 h-4 w-px shrink-0 bg-border" />
            <Button
              variant={editorOpen ? "secondary" : "ghost"}
              size="sm"
              className="rounded-full"
              onClick={onOpenWorkspace}
              aria-label={workspaceMode === "git" ? "Code" : "View files"}
              aria-pressed={editorOpen}
              aria-keyshortcuts={shortcutKeys("toggleWorkspace")}
              title={`${workspaceMode === "git" ? "Toggle code workspace" : "View files"} · ${shortcutLabel("toggleWorkspace")}`}
            >
              {workspaceMode === "git" ? <Code2Icon /> : <FilesIcon />}
              <span className="hidden sm:inline">
                {workspaceMode === "git" ? "Code" : "View files"}
              </span>
            </Button>
          </>
        ) : null}
      </div>
    </header>
  );
});
