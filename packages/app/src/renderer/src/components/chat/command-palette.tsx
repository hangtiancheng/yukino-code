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
        className="flex max-h-[calc(100dvh-64px)] w-[min(600px,calc(100vw-32px))] flex-col gap-0 overflow-hidden p-0 shadow-[var(--dialog-shadow)] sm:max-w-xl"
        showCloseButton={false}
      >
        <DialogTitle className="sr-only">Command center</DialogTitle>
        <DialogDescription className="sr-only">
          Search actions, commands, and skills
        </DialogDescription>
        <Command
          label="Command center"
          loop
          vimBindings={false}
          className="[&_[cmdk-item][data-selected=true]]:bg-accent [&_[cmdk-item][data-selected=true]]:text-accent-foreground [&_[cmdk-item]_kbd]:text-muted-foreground **:data-[slot=command-input-wrapper]:border-border h-auto max-h-[calc(100dvh-64px)] min-h-0 min-w-0 p-1.5 **:data-[slot=command-input-wrapper]:shrink-0 **:data-[slot=command-input-wrapper]:border-b **:data-[slot=command-input-wrapper]:px-2 **:data-[slot=command-input-wrapper]:pt-2 **:data-[slot=command-input-wrapper]:pb-3 **:data-[slot=input-group]:h-10! **:data-[slot=input-group]:min-h-10 **:data-[slot=input-group]:flex-nowrap [&_[cmdk-item]_kbd]:ml-auto [&_[cmdk-item]_kbd]:text-[10px] [&_[cmdk-item]>svg]:shrink-0 **:[[cmdk-input]]:block **:[[cmdk-input]]:h-full **:[[cmdk-input]]:w-full **:[[cmdk-input]]:min-w-0 **:[[cmdk-input]]:flex-1 **:[[cmdk-input]]:bg-transparent **:[[cmdk-input]]:pr-3 **:[[cmdk-input]]:text-sm **:[[cmdk-input]]:outline-none **:[[cmdk-item]]:min-h-10 **:[[cmdk-item]]:px-3 **:[[cmdk-item]]:py-2.5"
        >
          <CommandInput
            placeholder="Search actions, commands, and skills…"
            autoFocus
            aria-label="Search actions, commands, and skills"
          />
          <CommandList className="max-h-[min(440px,55dvh)] min-h-0 flex-1 overflow-y-auto overscroll-contain py-1.5">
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
                      <Kbd aria-hidden="true">{shortcutLabel(id)}</Kbd>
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
              <p role="alert" className="text-destructive px-4 py-2 text-xs">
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
                        <small className="text-muted-foreground block truncate text-[10px]">
                          {command.description}
                        </small>
                      </span>
                      <ArrowUpRightIcon className="ml-auto" />
                    </CommandItem>
                  ))}
              </CommandGroup>
            ))}
          </CommandList>
          <div className="border-border bg-background text-muted-foreground flex shrink-0 gap-4 border-t px-5 py-2.75 text-[10px]">
            <span>↑ ↓ to select</span>
            <span>↵ to open</span>
            <span className="ml-auto">esc to close</span>
          </div>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
