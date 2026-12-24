import { ImagePlusIcon, SquareIcon, ArrowUpIcon } from "lucide-react";
import {
  memo,
  type CSSProperties,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import {
  ImageAttachment,
  type Attachment,
} from "#/components/image-attachments.js";
import { SlashMenu } from "#/components/slash-menu.js";
import {
  Autocomplete,
  AutocompleteInput,
  AutocompleteList,
  AutocompleteItem,
} from "#/components/ui/autocomplete.js";
import { Badge } from "#/components/ui/badge.js";
import { Button } from "#/components/ui/button.js";
import { Input } from "#/components/ui/input.js";
import { Textarea } from "#/components/ui/textarea.js";
import { FILE_COMPLETE_DEBOUNCE_MS, IMAGE_UPLOAD_ERRORS } from "#/constants.js";
import { useImageUploads, type SendImage } from "#/hooks/use-image-uploads.js";
import { draftContent } from "#/lib/draft.js";
import type {
  ConnectionStatus,
  FileCompleteResponsePayload,
  ImageResultPayload,
  SlashCommand,
} from "#/types.js";
import { formatAtMention } from "@/conversation/mention.js";
import {
  MAX_IMAGES_PER_MESSAGE,
  MAX_CLIPBOARD_IMAGE_BYTES,
  MEDIA_TYPE_BY_EXTENSION,
} from "@/images/constants.js";

interface InputAreaProps {
  controls: ReactNode;
  connection: ConnectionStatus;
  connectionRevision: number;
  awaitingSetup: boolean;
  streaming: boolean;
  prefill?: { content: string; revision: number };
  thinkingLevel: string;
  commands: SlashCommand[];
  /** Steering messages queued for the in-flight run. */
  steering: string[];
  /** Messages queued as follow-ups while the turn is busy. */
  followUps: string[];
  /** Prompt history shared with the terminal (↑/↓ navigation). */
  history: string[];
  /** Latest @-mention completion response from the server. */
  fileMatches: FileCompleteResponsePayload | null;
  imageResults: ImageResultPayload[];
  onSend: (text: string) => boolean;
  onCancel: () => void;
  onRequestFileCompletions: (requestId: string, query: string) => void;
  onUploadImage: SendImage;
  onConsumeImageResult: (clientId: string) => void;
  onBackgroundShells: () => void;
}

function readImage({ file }: Attachment, signal: AbortSignal) {
  return new Promise<string | undefined>((resolve, reject) => {
    if (file.size > MAX_CLIPBOARD_IMAGE_BYTES) {
      resolve(undefined);
      return;
    }
    const reader = new FileReader();
    signal.addEventListener(
      "abort",
      () => {
        reader.abort();
      },
      { once: true },
    );
    reader.onabort = () => {
      reject(new Error("Image read cancelled."));
    };
    reader.onerror = () => {
      reject(reader.error ?? new Error("Could not read image."));
    };
    reader.onload = () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      resolve(result.slice(result.indexOf(",") + 1));
    };
    reader.readAsDataURL(file);
  });
}

let uploadCounter = 0;
function nextUploadId(): string {
  uploadCounter += 1;
  return `img_${Date.now().toString(36)}_${String(uploadCounter)}`;
}

function atQueryBefore(value: string, caret: number): string | null {
  if (value.startsWith("/") || value.trimStart().startsWith("!")) {
    return null;
  }
  const before = value.slice(0, caret);
  const match = /(?:^|\s)@([^\s]*)$/u.exec(before);
  return match ? match[1] : null;
}

export const InputArea = memo(function InputArea({
  controls,
  connection,
  connectionRevision,
  awaitingSetup,
  streaming,
  prefill,
  thinkingLevel,
  commands,
  steering,
  followUps,
  history,
  fileMatches,
  imageResults,
  onSend,
  onCancel,
  onRequestFileCompletions,
  onUploadImage,
  onConsumeImageResult,
  onBackgroundShells,
}: InputAreaProps) {
  const connected = connection === "connected";
  const canSend = connection !== "unauthorized" && !awaitingSetup;
  const canAttach = connected && !awaitingSetup;
  const [value, setValue] = useState("");
  useEffect(() => {
    if (prefill?.revision) {
      setValue(prefill.content);
      setCaret(prefill.content.length);
    }
  }, [prefill]);
  const [caret, setCaret] = useState(0);
  const [slashOpen, setSlashOpen] = useState(false);
  const [slashCursor, setSlashCursor] = useState(0);
  const [blockedHint, setBlockedHint] = useState("");
  const [atCursor, setAtCursor] = useState(0);
  const [atDismissed, setAtDismissed] = useState(false);
  const { images: uploads, setImages: setUploads } = useImageUploads({
    connection,
    connectionRevision,
    imageResults,
    consumeImageResult: onConsumeImageResult,
    read: readImage,
    send: onUploadImage,
    errors: IMAGE_UPLOAD_ERRORS,
  });
  const failedUploads = uploads.filter((image) => image.message);
  const content = draftContent(value, uploads);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const blockedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const historyIndexRef = useRef(-1);
  const historyDraftRef = useRef<string | null>(null);
  const atRequestRef = useRef("");

  const filtered = useMemo<SlashCommand[]>(() => {
    if (streaming) {
      return [];
    }
    if (!value.startsWith("/") || value.includes(" ") || value.includes("\n")) {
      return [];
    }
    const prefix = value.slice(1).toLowerCase();
    return commands.filter((c) => c.name.toLowerCase().startsWith(prefix));
  }, [value, commands, streaming]);

  useEffect(() => {
    setSlashOpen(filtered.length > 0);
    setSlashCursor(0);
  }, [filtered]);

  // ---- @-mention completion ----
  const atQuery = useMemo(() => {
    if (slashOpen) {
      return null;
    }
    return atQueryBefore(value, caret);
  }, [value, caret, slashOpen]);

  useEffect(() => {
    if (atQuery === null) {
      return;
    }
    const requestId = `at_${Date.now().toString(36)}_${String(Math.random()).slice(2, 8)}`;
    const timer = setTimeout(() => {
      atRequestRef.current = requestId;
      onRequestFileCompletions(requestId, atQuery);
    }, FILE_COMPLETE_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [atQuery, onRequestFileCompletions]);

  const atMatches =
    atQuery !== null &&
    !atDismissed &&
    fileMatches !== null &&
    fileMatches.requestId === atRequestRef.current
      ? fileMatches.matches
      : [];

  useEffect(() => {
    setAtCursor(0);
  }, [atMatches.length, atQuery]);

  const applyAtMatch = useCallback(
    (match: string) => {
      const el = textareaRef.current;
      const currentCaret = el?.selectionStart ?? value.length;
      const query = atQueryBefore(value, currentCaret);
      if (query === null) {
        return;
      }
      const tokenStart = currentCaret - query.length - 1;
      const insertion = formatAtMention(match);
      const next =
        value.slice(0, tokenStart) + insertion + value.slice(currentCaret);
      setValue(next);
      setAtDismissed(true);
      requestAnimationFrame(() => {
        if (el) {
          const position = tokenStart + insertion.length;
          el.focus();
          el.setSelectionRange(position, position);
          setCaret(position);
        }
      });
    },
    [value],
  );

  function uploadImages(files: FileList, event?: { preventDefault(): void }) {
    const images = Array.from(files).filter((file) =>
      file.type.startsWith("image/"),
    );
    if (!images.length) {
      return;
    }
    event?.preventDefault();
    if (!canSend) {
      flashHint(
        awaitingSetup
          ? "Answer the pending request to attach images."
          : "Reconnect to attach images.",
      );
      return;
    }
    if (images.length + uploads.length > MAX_IMAGES_PER_MESSAGE) {
      flashHint(
        `Attach up to ${String(MAX_IMAGES_PER_MESSAGE)} images per message.`,
      );
      return;
    }
    const picked = images.map((file) => ({
      clientId: nextUploadId(),
      file,
      name: file.name || "image.png",
    }));
    setUploads((current) => [...current, ...picked]);
    textareaRef.current?.focus();
  }

  useEffect(
    () => () => {
      if (blockedTimerRef.current) {
        clearTimeout(blockedTimerRef.current);
      }
    },
    [],
  );

  function flashHint(message: string): void {
    setBlockedHint(message);
    if (blockedTimerRef.current) {
      clearTimeout(blockedTimerRef.current);
    }
    blockedTimerRef.current = setTimeout(() => {
      setBlockedHint("");
    }, 4000);
  }

  const selectSlash = (index: number) => {
    const cmd = filtered[index];
    if (!cmd) {
      return;
    }
    setValue(`/${cmd.name} `);
    setSlashOpen(false);
    textareaRef.current?.focus();
  };

  const send = () => {
    if (!canSend || !content) {
      return;
    }
    if (!onSend(content)) {
      flashHint("Message could not be sent. Your draft is still here.");
      return;
    }
    setUploads([]);
    setValue("");
    setSlashOpen(false);
    setAtDismissed(false);
    setBlockedHint("");
    historyIndexRef.current = -1;
    historyDraftRef.current = null;
  };

  /** ↑/↓ prompt-history navigation when the caret is at a vertical edge. */
  const navigateHistory = (direction: -1 | 1): boolean => {
    if (history.length === 0) {
      return false;
    }
    const index = historyIndexRef.current;
    if (direction === -1) {
      const next = index === -1 ? history.length - 1 : Math.max(0, index - 1);
      if (index === -1) {
        historyDraftRef.current = value;
      }
      historyIndexRef.current = next;
      const entry = history[next];
      if (entry !== undefined) {
        setValue(entry);
      }
      return true;
    }
    if (index === -1) {
      return false;
    }
    const next = index + 1;
    if (next >= history.length) {
      historyIndexRef.current = -1;
      setValue(historyDraftRef.current ?? "");
      historyDraftRef.current = null;
      return true;
    }
    historyIndexRef.current = next;
    const entry = history[next];
    if (entry !== undefined) {
      setValue(entry);
    }
    return true;
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    // While an IME composition is active, Enter/arrows/Escape belong to the
    // composition window — never send or navigate mid-composition.
    if (e.nativeEvent.isComposing) {
      return;
    }
    setCaret(e.currentTarget.selectionStart ?? value.length);

    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "b") {
      e.preventDefault();
      onBackgroundShells();
      return;
    }

    if (slashOpen || atMatches.length > 0) {
      if (
        e.key === "ArrowUp" ||
        e.key === "ArrowDown" ||
        (e.key === "Enter" && !e.shiftKey)
      ) {
        return;
      }
      if (e.key === "Tab" && !e.shiftKey) {
        e.preventDefault();
        if (slashOpen) {
          selectSlash(slashCursor);
        } else if (atMatches[atCursor]) {
          applyAtMatch(atMatches[atCursor]);
        }
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setSlashOpen(false);
        setAtDismissed(true);
        return;
      }
    }

    if (e.key === "Escape") {
      e.preventDefault();
      if (streaming) {
        onCancel();
      }
      return;
    }

    if (e.key === "ArrowUp" && !e.shiftKey) {
      const el = e.currentTarget;
      const currentCaret = el.selectionStart ?? 0;
      const onFirstLine = !value.slice(0, currentCaret).includes("\n");
      if (onFirstLine && navigateHistory(-1)) {
        e.preventDefault();
        return;
      }
    }
    if (e.key === "ArrowDown" && !e.shiftKey) {
      const el = e.currentTarget;
      const currentCaret = el.selectionStart ?? 0;
      const onLastLine = !value.slice(currentCaret).includes("\n");
      if (onLastLine && historyIndexRef.current !== -1 && navigateHistory(1)) {
        e.preventDefault();
        return;
      }
    }

    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

  const trimmed = value.trimStart();
  const bashMode = trimmed.startsWith("!");
  const bashExcluded = trimmed.startsWith("!!");
  const composerStyle: CSSProperties & Record<"--composer-accent", string> = {
    "--composer-accent": bashMode
      ? "var(--yukino-bash-mode)"
      : `var(--yukino-thinking-${thinkingLevel.toLowerCase() || "off"})`,
  };

  return (
    <Autocomplete<string>
      items={slashOpen ? filtered.map((command) => command.name) : atMatches}
      filter={null}
      inline
      open={slashOpen || atMatches.length > 0}
      autoHighlight="always"
      value={value}
      onValueChange={(next, details) => {
        if (details.reason === "input-change") {
          setValue(next);
          setAtDismissed(false);
        }
      }}
      onOpenChange={(open) => {
        if (!open) {
          setSlashOpen(false);
          setAtDismissed(true);
        }
      }}
      onItemHighlighted={(item) => {
        if (slashOpen) {
          setSlashCursor(
            Math.max(
              0,
              filtered.findIndex((command) => command.name === item),
            ),
          );
        } else {
          setAtCursor(Math.max(0, atMatches.indexOf(item ?? "")));
        }
      }}
    >
      <div className="composer shrink-0">
        <div className="chat-width relative pt-2">
          {slashOpen && (
            <SlashMenu commands={filtered} onSelect={selectSlash} />
          )}
          {atMatches.length > 0 && (
            <AutocompleteList
              aria-label="File completions"
              className="completion-menu absolute bottom-full mb-2"
            >
              {atMatches.map((match) => (
                <AutocompleteItem
                  key={match}
                  value={match}
                  onClick={() => {
                    applyAtMatch(match);
                  }}
                >
                  <span className="truncate font-mono text-xs text-foreground">
                    {match}
                  </span>
                </AutocompleteItem>
              ))}
            </AutocompleteList>
          )}
          {(steering.length > 0 || followUps.length > 0) && (
            <div
              className="mb-2 flex max-h-20 flex-wrap gap-1.5 overflow-y-auto"
              role="status"
              aria-label="Queued messages"
            >
              {steering.map((text, index) => (
                <Badge
                  variant="outline"
                  key={`steer_${text}_${String(index)}`}
                  className="max-w-full truncate rounded-full border border-accent/30 bg-accent/6 px-2.5 py-0.5 font-mono text-[11px] text-accent"
                  title={text}
                >
                  {`steering: ${text}`}
                </Badge>
              ))}
              {followUps.map((text, index) => (
                <Badge
                  variant="outline"
                  key={`follow_${text}_${String(index)}`}
                  className="max-w-full truncate rounded-full border border-warning/30 bg-warning-bg px-2.5 py-0.5 font-mono text-[11px] text-warning"
                  title={text}
                >
                  {`follow-up: ${text}`}
                </Badge>
              ))}
            </div>
          )}
          {blockedHint && (
            <p className="mb-2 font-mono text-[11px] text-warning" role="alert">
              {blockedHint}
            </p>
          )}
          <div
            style={composerStyle}
            className="composer-field rounded-[1.4rem] border bg-panel shadow-sm transition-[border-color,box-shadow]"
            onDrop={(event) => {
              uploadImages(event.dataTransfer.files, event);
            }}
            onDragOver={(event) => {
              event.preventDefault();
            }}
          >
            <Input
              ref={fileInputRef}
              type="file"
              accept={[...new Set(Object.values(MEDIA_TYPE_BY_EXTENSION))].join(
                ",",
              )}
              multiple
              className="hidden"
              onChange={(event) => {
                if (event.target.files) {
                  uploadImages(event.target.files);
                }
                event.target.value = "";
              }}
            />
            {uploads.length > 0 && (
              <div
                aria-label="Attached images"
                role="group"
                className="flex gap-4 overflow-x-auto px-4 pt-4 pb-1"
              >
                {uploads.map((image) => (
                  <ImageAttachment
                    key={image.clientId}
                    image={image}
                    remove={() => {
                      setUploads((current) =>
                        current.filter(
                          (entry) => entry.clientId !== image.clientId,
                        ),
                      );
                    }}
                  />
                ))}
              </div>
            )}
            {failedUploads.length > 0 && (
              <div className="mx-4 mt-1 flex items-start gap-2">
                <div
                  role="alert"
                  className="max-h-16 min-w-0 flex-1 space-y-1 overflow-y-auto text-xs wrap-anywhere text-error"
                >
                  {failedUploads.map((image) => (
                    <div
                      key={image.clientId}
                      className="flex items-center gap-2"
                    >
                      <span>
                        {image.name} · {image.message}
                      </span>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        aria-label={`Retry ${image.name}`}
                        disabled={!canAttach}
                        onClick={() => {
                          const clientId = nextUploadId();
                          setUploads((current) =>
                            current.map((entry) =>
                              entry === image
                                ? { ...entry, clientId, message: undefined }
                                : entry,
                            ),
                          );
                        }}
                      >
                        Retry
                      </Button>
                    </div>
                  ))}
                </div>
                {failedUploads.length > 1 && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      setUploads((current) =>
                        current.filter((image) => !image.message),
                      );
                    }}
                  >
                    Remove failed
                  </Button>
                )}
              </div>
            )}
            <AutocompleteInput
              render={
                <Textarea
                  ref={textareaRef}
                  rows={1}
                  value={value}
                  onChange={(e) => {
                    setValue(e.target.value);
                    setCaret(e.target.selectionStart ?? 0);
                    setAtDismissed(false);
                  }}
                  onKeyDown={onKeyDown}
                  onKeyUp={(e) => {
                    setCaret(e.currentTarget.selectionStart ?? 0);
                  }}
                  onClick={(e) => {
                    setCaret(e.currentTarget.selectionStart ?? 0);
                  }}
                  onSelect={(e) => {
                    setCaret(e.currentTarget.selectionStart ?? 0);
                  }}
                  onPaste={(event) => {
                    uploadImages(event.clipboardData.files, event);
                  }}
                  placeholder={
                    awaitingSetup
                      ? "Answer the pending request to continue…"
                      : streaming
                        ? "Steer the current task…"
                        : "Message Yukino…"
                  }
                  className="block max-h-[min(12.5rem,30dvh)] min-h-14 resize-none rounded-none border-0 bg-transparent px-4 py-3.5 text-base leading-relaxed text-bright shadow-none placeholder:text-muted focus-visible:ring-0 md:text-[15px] dark:bg-transparent"
                  aria-label="Message input"
                />
              }
            />
            {bashMode && (
              <span className="mx-3 mb-2 inline-block rounded-lg border border-warning/40 bg-warning-bg px-2 py-0.5 font-mono text-[10px] font-semibold text-warning">
                {bashExcluded ? "Bash · excluded" : "Bash"}
              </span>
            )}
            <div className="flex min-w-0 items-center gap-1 p-2 sm:gap-2 sm:p-2.5">
              <Button
                type="button"
                variant="ghost"
                size="icon-lg"
                aria-label="Attach images"
                title="Attach images, paste or drop"
                disabled={
                  !canAttach || uploads.length >= MAX_IMAGES_PER_MESSAGE
                }
                onClick={() => fileInputRef.current?.click()}
              >
                <ImagePlusIcon className="size-[19px]" aria-hidden="true" />
              </Button>
              {controls}
              {streaming && (
                <Button
                  type="button"
                  onClick={onCancel}
                  disabled={!connected}
                  aria-label="Stop the current turn"
                  title="Cancel the running turn (Esc)"
                  className="size-9 rounded-full border border-error/40 bg-error-bg text-error transition-colors hover:border-error"
                >
                  <SquareIcon
                    className="size-2.5"
                    fill="currentColor"
                    aria-hidden="true"
                  />
                </Button>
              )}
              <Button
                type="button"
                onClick={send}
                disabled={!canSend || !content}
                variant="default"
                size="icon-lg"
                className="rounded-full disabled:bg-surface disabled:text-muted disabled:opacity-100"
                aria-label={
                  streaming ? "Send steering message" : "Send message"
                }
              >
                <ArrowUpIcon className="size-5" aria-hidden="true" />
              </Button>
            </div>
          </div>
        </div>
      </div>
    </Autocomplete>
  );
});
