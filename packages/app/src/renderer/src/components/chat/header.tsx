import { Button } from "@renderer/components/ui/button";
import {
  shortcutKeys,
  shortcutLabel,
} from "@renderer/lib/application-shortcuts";
import { folderName } from "@renderer/lib/utils";
import type { InitState } from "@shared/ipc-types";
import {
  BoxesIcon,
  ChevronDownIcon,
  Code2Icon,
  FilesIcon,
  FolderOpenIcon,
  PanelLeftIcon,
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
}): React.JSX.Element {
  const cwd = init?.cwd;
  return (
    <header className="workspace-toolbar flex h-14 min-w-0 shrink-0 items-center gap-2.5 border-b px-4">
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
        <FolderOpenIcon className="text-accent-foreground size-3.75 shrink-0" />
        <span className="truncate">
          {cwd ? folderName(cwd) : "Open project"}
        </span>
        <ChevronDownIcon className="text-muted-foreground size-3 shrink-0" />
      </button>
      <ChevronRightIcon className="text-input size-3 shrink-0" />
      <span
        className="text-muted-foreground min-w-0 flex-1 truncate text-xs"
        title={sessionTitle}
      >
        {sessionTitle}
      </span>

      <div className="ml-auto flex shrink-0 items-center gap-1">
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
          onClick={onOpenSettings}
          aria-label="Settings"
          aria-keyshortcuts={shortcutKeys("settings")}
          title={`Settings · ${shortcutLabel("settings")}`}
        >
          <Settings2Icon />
        </Button>
        {workspaceMode ? (
          <>
            <span className="bg-border mx-1 h-4 w-px shrink-0" />
            <Button
              variant={editorOpen ? "secondary" : "ghost"}
              size="sm"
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
