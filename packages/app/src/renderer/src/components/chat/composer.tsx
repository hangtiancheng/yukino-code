// The message input: auto-growing textarea, Enter to send, Shift+Enter for a
// newline, and a Send/Stop button that reflects streaming state. Typing "/"
// at the start of a space-free input summons the slash command panel; arrow
// keys navigate it, Tab/Enter insert (or run) the highlighted command.

import { Button } from "@renderer/components/ui/button";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { Textarea } from "@renderer/components/ui/textarea";
import { usePreferences } from "@renderer/lib/preferences";
import type { CommandSummary, MessageDelivery } from "@shared/ipc-types";
import { cn } from "cn";
import {
  ArrowUpIcon,
  CornerDownLeftIcon,
  SquareIcon,
  PaperclipIcon,
  XIcon,
  ChevronDownIcon,
  CpuIcon,
  ShieldCheckIcon,
} from "lucide-react";
import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

function filterCommands(
  commands: CommandSummary[],
  query: string,
): CommandSummary[] {
  if (!query) {
    return commands;
  }
  return commands.filter(
    (command) =>
      command.name.toLowerCase().includes(query) ||
      command.description.toLowerCase().includes(query),
  );
}

export const Composer = memo(function Composer({
  streaming,
  disabled,
  onSend,
  onAbort,
  draft,
  model,
  permissionMode,
  onOpenSettings,
  onPermissionMode,
}: {
  streaming: boolean;
  disabled: boolean;
  onSend: (text: string, delivery: MessageDelivery) => void;
  onAbort: () => void;
  draft: { text: string; id: number; append: boolean } | null;
  model: string;
  permissionMode: string;
  onOpenSettings: () => void;
  onPermissionMode: (
    mode: "default" | "acceptEdits" | "plan" | "bypassPermissions",
  ) => void;
}): React.JSX.Element {
  const { display } = usePreferences();
  const [delivery, setDelivery] = useState<MessageDelivery>("steer");
  const ref = useRef<HTMLTextAreaElement>(null);
  const [commands, setCommands] = useState<CommandSummary[]>([]);
  const [query, setQuery] = useState<string | null>(null);
  const [highlighted, setHighlighted] = useState(0);
  const panelOpen = query !== null;
  const [attachments, setAttachments] = useState<string[]>([]);
  const [hasText, setHasText] = useState(false);
  const [pastingImage, setPastingImage] = useState(false);
  const addAttachments = (paths: string[]): void => {
    setAttachments((current) => [...new Set([...current, ...paths])]);
  };

  useEffect(() => {
    if (!draft) {
      return;
    }
    const frame = requestAnimationFrame(() => {
      if (ref.current) {
        ref.current.value =
          draft.append && ref.current.value.trim()
            ? `${ref.current.value}\n\n${draft.text}`
            : draft.text;
        ref.current.style.height = "auto";
        ref.current.style.height = `${Math.min(ref.current.scrollHeight, 256)}px`;
        ref.current.focus();
        ref.current.selectionStart = ref.current.value.length;
        ref.current.selectionEnd = ref.current.value.length;
        setHasText(Boolean(ref.current.value.trim()));
        setQuery(null);
      }
    });
    return () => {
      cancelAnimationFrame(frame);
    };
  }, [draft]);

  useEffect(() => {
    if (!panelOpen) {
      return;
    }
    void window.electronApi
      .listCommands()
      .then(setCommands)
      .catch((error: unknown) => toast.error(String(error)));
  }, [panelOpen]);

  const matches = useMemo(
    () =>
      query === null
        ? []
        : filterCommands(commands, query).slice(
            0,
            display.autocomplete_max_visible,
          ),
    [commands, query, display.autocomplete_max_visible],
  );

  /** Panel is open while the input is a bare "/query" token (no spaces). */
  const syncPanel = useCallback(() => {
    const textarea = ref.current;
    if (!textarea) {
      return;
    }
    const value = textarea.value;
    const isSlash = value.startsWith("/") && !/\s/.test(value);
    setQuery(isSlash ? value.slice(1).toLowerCase() : null);
    setHighlighted(0);
  }, []);

  const insertCommand = useCallback((command: CommandSummary) => {
    const textarea = ref.current;
    if (!textarea) {
      return;
    }
    textarea.value = `/${command.name} `;
    textarea.focus();
    setHasText(true);
    setQuery(null);
  }, []);

  const submit = useCallback(() => {
    if (disabled || pastingImage) {
      return;
    }
    const textarea = ref.current;
    if (!textarea) {
      return;
    }
    const text = [
      textarea.value.trim(),
      ...attachments.map((path) => `@"${path}"`),
    ]
      .filter(Boolean)
      .join("\n");
    if (!text) {
      return;
    }
    onSend(text, streaming ? delivery : "steer");
    textarea.value = "";
    textarea.style.height = "auto";
    setQuery(null);
    setAttachments([]);
    setHasText(false);
  }, [onSend, attachments, disabled, streaming, delivery, pastingImage]);

  return (
    <div className="composer-frame">
      {attachments.length ? (
        <div className="flex flex-wrap gap-1 px-3 pt-3">
          {attachments.map((path) => (
            <span
              className="inline-flex items-center gap-1.25 rounded-[6px] bg-secondary px-1.75 py-1 text-[11px] text-secondary-foreground"
              key={path}
            >
              <PaperclipIcon className="size-3" />
              <span className="max-w-40 truncate" title={path}>
                {path.split(/[\\/]/u).pop()}
              </span>
              <button
                aria-label={`Remove ${path}`}
                onClick={() => {
                  setAttachments((current) =>
                    current.filter((item) => item !== path),
                  );
                }}
              >
                <XIcon className="size-3" />
              </button>
            </span>
          ))}
        </div>
      ) : null}
      <div className="flex items-end gap-2 px-3 pt-2.5">
        {query !== null && matches.length > 0 ? (
          <div
            role="listbox"
            aria-label="Commands"
            className="absolute bottom-full left-0 z-20 mb-2 max-h-72 w-full overflow-x-hidden overflow-y-auto rounded-lg border border-border bg-popover py-1 shadow-lg"
          >
            {matches.map((command, index) => (
              <button
                key={command.name}
                type="button"
                role="option"
                aria-selected={index === highlighted}
                className={cn(
                  "flex w-full items-baseline gap-2 px-3 py-1.5 text-left text-sm",
                  index === highlighted ? "bg-accent" : "hover:bg-accent/50",
                )}
                onMouseEnter={() => {
                  setHighlighted(index);
                }}
                // preventDefault keeps textarea focus; click inserts the command.
                onMouseDown={(event) => {
                  event.preventDefault();
                }}
                onClick={() => {
                  insertCommand(command);
                }}
              >
                <span
                  className="max-w-[45%] min-w-0 shrink-0 truncate font-mono text-xs font-medium"
                  title={`/${command.name}`}
                >
                  /{command.name}
                </span>
                <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
                  {command.description}
                </span>
                {index === highlighted ? (
                  <CornerDownLeftIcon className="ml-auto size-3 shrink-0 self-center text-muted-foreground" />
                ) : null}
              </button>
            ))}
          </div>
        ) : null}

        <Textarea
          style={{ padding: display.editor_padding * 4 }}
          ref={ref}
          rows={1}
          autoFocus
          aria-label="Task input"
          placeholder={
            disabled
              ? "Not connected"
              : streaming
                ? "Add a follow-up…"
                : "Describe a task, or use / for skills…"
          }
          disabled={disabled}
          className="max-h-52 min-h-10 min-w-0 flex-1 resize-none overflow-y-auto border-0 bg-transparent px-1 py-1 text-sm leading-5.5 shadow-none focus-visible:ring-0 md:text-sm dark:bg-transparent"
          onChange={(event) => {
            const textarea = event.currentTarget;
            textarea.style.height = "auto";
            textarea.style.height = `${Math.min(textarea.scrollHeight, 256)}px`;
            setHasText(Boolean(textarea.value.trim()));
            syncPanel();
          }}
          onPaste={(event) => {
            const hasImage = [...event.clipboardData.items].some(
              (item) => item.kind === "file" && item.type.startsWith("image/"),
            );
            if (!hasImage || event.clipboardData.getData("text/plain")) {
              return;
            }
            event.preventDefault();
            if (pastingImage) {
              return;
            }
            setPastingImage(true);
            void window.electronApi
              .pasteImage()
              .then((path) => {
                addAttachments([path]);
              })
              .catch((error: unknown) => toast.error(String(error)))
              .finally(() => {
                setPastingImage(false);
              });
          }}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) {
              return;
            }
            if (query !== null && matches.length > 0) {
              if (event.key === "ArrowDown") {
                event.preventDefault();
                setHighlighted((value) => (value + 1) % matches.length);
                return;
              }
              if (event.key === "ArrowUp") {
                event.preventDefault();
                setHighlighted(
                  (value) => (value - 1 + matches.length) % matches.length,
                );
                return;
              }
              if (event.key === "Tab") {
                event.preventDefault();
                const command = matches[highlighted];
                if (command) {
                  insertCommand(command);
                }
                return;
              }
              if (event.key === "Escape") {
                event.preventDefault();
                setQuery(null);
                return;
              }
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                const command = matches[highlighted];
                // An exact match runs immediately; otherwise the highlighted
                // entry is inserted so arguments can be added before sending.
                if (command?.name === query) {
                  const textarea = ref.current;
                  if (textarea) {
                    textarea.value = `/${command.name}`;
                  }
                  submit();
                } else if (command) {
                  insertCommand(command);
                }
                return;
              }
            }
            if (event.key === "Enter" && !event.shiftKey) {
              event.preventDefault();
              submit();
            }
          }}
        />
      </div>
      <div className="flex items-center gap-1 px-2.5 py-1.5">
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={disabled}
          title="Add files or images"
          aria-label="Add files or images"
          onClick={() => {
            void window.electronApi
              .selectAttachments()
              .then(addAttachments)
              .catch((error: unknown) => toast.error(String(error)));
          }}
        >
          <PaperclipIcon />
        </Button>
        {streaming && (hasText || attachments.length > 0) ? (
          <ChoiceSelect
            label="Message delivery"
            value={delivery}
            compact
            className="h-7 min-w-0 flex-1 border-transparent px-1.5 text-[11px] text-muted-foreground"
            options={[
              { value: "steer", label: "Steer current run" },
              { value: "followUp", label: "Queue follow-up" },
            ]}
            onValueChange={setDelivery}
          />
        ) : (
          <button
            className="mr-auto flex h-7 min-w-0 items-center gap-1.5 rounded-md px-1.5 text-xs text-muted-foreground hover:bg-muted hover:text-accent-foreground"
            onClick={onOpenSettings}
            disabled={streaming}
            title={model}
          >
            <CpuIcon className="size-3.25 shrink-0" />
            <span className="truncate">{model}</span>
            <ChevronDownIcon className="h-3.25 w-2.5 shrink-0" />
          </button>
        )}
        {streaming ? (
          <Button
            size="icon-sm"
            variant="secondary"
            className="rounded-full"
            onClick={onAbort}
            title="Stop task"
            aria-label="Stop task"
          >
            <SquareIcon className="size-3 fill-current" />
          </Button>
        ) : null}
        <Button
          size="sm"
          onClick={submit}
          disabled={
            disabled || pastingImage || (!hasText && !attachments.length)
          }
          className="h-7 rounded-full px-2.5 text-xs"
        >
          {streaming ? (delivery === "steer" ? "Steer" : "Follow up") : "Send"}
          <ArrowUpIcon className="size-3.5" />
        </Button>
      </div>
      <div className="mx-2.5 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-border/65 px-0.5 py-1 text-[11px] text-muted-foreground">
        <ChoiceSelect
          label="Agent permission mode"
          value={
            permissionMode as
              "default" | "acceptEdits" | "plan" | "bypassPermissions"
          }
          disabled={streaming || disabled}
          onValueChange={onPermissionMode}
          compact
          icon={<ShieldCheckIcon />}
          className="h-6.5 max-w-full border-transparent px-1 text-[11px] text-foreground hover:bg-accent dark:hover:bg-accent"
          options={[
            { value: "default", label: "Ask before actions" },
            { value: "acceptEdits", label: "Auto-accept edits" },
            { value: "plan", label: "Plan only" },
            { value: "bypassPermissions", label: "Allow all tools" },
          ]}
        />
        <span className="ml-auto shrink-0">⇧ ↵ New line</span>
      </div>
    </div>
  );
});
