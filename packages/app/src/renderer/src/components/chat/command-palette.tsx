import {
  Command,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandGroup,
  CommandItem,
} from "@renderer/components/ui/command";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@renderer/components/ui/dialog";
import { Kbd } from "@renderer/components/ui/kbd";
import {
  shortcutKeys,
  shortcutLabel,
} from "@renderer/lib/application-shortcuts";
import { workbenchPages } from "@renderer/lib/workbench-pages";
import {
  applicationActions,
  type ApplicationAction,
  type ApplicationActionAvailability,
} from "@shared/application-actions";
import type { CommandSummary } from "@shared/ipc-types";
import type { WorkbenchPage } from "@shared/workspace-types";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowUpRightIcon,
  BoxesIcon,
  Code2Icon,
  FilesIcon,
  FolderOpenIcon,
  PanelLeftIcon,
  PictureInPicture2Icon,
  PlusIcon,
  SaveIcon,
  Settings2Icon,
  TerminalIcon,
  type LucideIcon,
} from "lucide-react";

export function CommandPalette({
  open,
  onOpenChange,
  busy,
  connected,
  onCommand,
  onDraft,
  actionAvailability,
  onAction,
  onOpenRuntime,
  workspaceMode,
}: {
  open: boolean;
  onOpenChange: (value: boolean) => void;
  busy: boolean;
  connected: boolean;
  onCommand: (value: string) => void;
  onDraft: (value: string) => void;
  actionAvailability: ApplicationActionAvailability;
  onAction: (action: ApplicationAction) => void;
  onOpenRuntime: (page?: WorkbenchPage) => void;
  workspaceMode: "git" | "files" | null;
}): React.JSX.Element {
  const disabled = busy || !connected;
  const workspaceActions: {
    id: ApplicationAction;
    icon: LucideIcon;
    label?: string;
  }[] = [
    { id: "newSession", icon: PlusIcon },
    { id: "openProject", icon: FolderOpenIcon },
    { id: "saveFile", icon: SaveIcon },
    { id: "toggleSidebar", icon: PanelLeftIcon },
    {
      id: "toggleWorkspace",
      icon: workspaceMode === "files" ? FilesIcon : Code2Icon,
      label: workspaceMode === "files" ? "View files" : "Toggle code workspace",
    },
    { id: "openMonitor", icon: PictureInPicture2Icon },
    { id: "openWorkbench", icon: BoxesIcon },
    { id: "settings", icon: Settings2Icon },
  ];
  const commands = useQuery({
    queryKey: ["commands"],
    queryFn: () => window.electronApi.listCommands(),
    enabled: open && connected,
    staleTime: 0,
  });
  const select = (action: () => void): void => {
    onOpenChange(false);
    action();
  };
  const chooseCommand = (command: CommandSummary): void => {
    select(() => {
      if (
        command.type === "prompt" ||
        command.type === "skill_fork" ||
        command.name === "goal"
      ) {
        onDraft(`/${command.name} `);
      } else {
        onCommand(`/${command.name}`);
      }
    });
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="flex max-h-[calc(100dvh-48px)] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl"
        showCloseButton={false}
      >
        <DialogTitle className="sr-only">Command center</DialogTitle>
        <DialogDescription className="sr-only">
          Search actions, commands, and skills
        </DialogDescription>
        <Command label="Command center" loop vimBindings={false}>
          <CommandInput
            placeholder="Search actions, commands, and skills…"
            autoFocus
            aria-label="Search actions, commands, and skills"
          />
          <CommandList className="max-h-[min(440px,55dvh)]">
            <CommandEmpty>
              {connected && commands.isPending
                ? "Loading…"
                : "No matching actions"}
            </CommandEmpty>
            <CommandGroup heading="Workspace">
              {workspaceActions.map(({ id, icon: Icon, label }) => {
                const name = label ?? applicationActions[id].label;
                const keys = shortcutKeys(id);
                return (
                  <CommandItem
                    key={id}
                    value={name}
                    aria-keyshortcuts={keys}
                    onSelect={() => {
                      onAction(id);
                    }}
                    disabled={!actionAvailability[id]}
                  >
                    <Icon />
                    <span className="min-w-0 flex-1 truncate">{name}</span>
                    {keys ? (
                      <Kbd aria-hidden="true" className="text-[11px]">
                        {shortcutLabel(id)}
                      </Kbd>
                    ) : (
                      <ArrowUpRightIcon className="ml-auto" />
                    )}
                  </CommandItem>
                );
              })}
            </CommandGroup>
            {connected ? (
              <CommandGroup heading="Workbench">
                {workbenchPages
                  .filter((page) => page.id !== "overview")
                  .map((page) => (
                    <CommandItem
                      key={page.id}
                      value={`Workbench ${page.label}`}
                      onSelect={() => {
                        select(() => {
                          onOpenRuntime(page.id);
                        });
                      }}
                    >
                      <page.icon />
                      <span className="min-w-0 flex-1 truncate">
                        {page.label}
                      </span>
                      <ArrowUpRightIcon className="ml-auto" />
                    </CommandItem>
                  ))}
              </CommandGroup>
            ) : null}
            {commands.error ? (
              <p role="alert" className="px-4 py-2 text-xs text-destructive">
                {commands.error.message}
              </p>
            ) : null}
            {(["Commands", "Skills"] as const).map((group) => (
              <CommandGroup heading={group} key={group}>
                {(commands.data ?? [])
                  .filter((item) =>
                    group === "Skills" ? item.isSkill : !item.isSkill,
                  )
                  .map((command) => (
                    <CommandItem
                      key={command.name}
                      value={`/${command.name} ${command.description}`}
                      disabled={disabled}
                      onSelect={() => {
                        chooseCommand(command);
                      }}
                    >
                      <TerminalIcon />
                      <span className="flex min-w-0 flex-1 flex-col gap-0.75">
                        <span className="truncate">/{command.name}</span>
                        <small className="block truncate text-[11px] text-muted-foreground">
                          {command.description}
                        </small>
                      </span>
                      <ArrowUpRightIcon className="ml-auto" />
                    </CommandItem>
                  ))}
              </CommandGroup>
            ))}
          </CommandList>
          <div className="flex shrink-0 items-center gap-3 border-t border-border/70 bg-surface px-4 py-2 text-[11px] text-muted-foreground">
            <span>
              <Kbd>↑ ↓</Kbd> Select
            </span>
            <span>
              <Kbd>↵</Kbd> Open
            </span>
            <span className="ml-auto">
              <Kbd>Esc</Kbd> Close
            </span>
          </div>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
