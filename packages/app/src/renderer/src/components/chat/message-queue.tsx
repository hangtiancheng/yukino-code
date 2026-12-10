import { Button } from "@renderer/components/ui/button";
import type { QueuedMessage } from "@shared/agent-types";
import { ListOrderedIcon, PencilIcon, XIcon } from "lucide-react";
import { memo, useState } from "react";
import { toast } from "sonner";

export const MessageQueue = memo(function MessageQueue({
  entries,
  onRecall,
}: {
  entries: QueuedMessage[];
  onRecall: (text: string) => void;
}): React.JSX.Element | null {
  const [pending, setPending] = useState<string | null>(null);
  if (!entries.length) {
    return null;
  }
  const remove = async (id: string, recall: boolean): Promise<void> => {
    setPending(id);
    try {
      const text = await window.electronApi.cancelQueuedMessage(id);
      if (recall) {
        onRecall(text);
      }
    } catch (error) {
      toast.error(error instanceof Error ? error.message : String(error));
    } finally {
      setPending(null);
    }
  };
  return (
    <details
      className="mb-2.5 rounded-xl border border-border/75 bg-surface"
      open
    >
      <summary className="flex cursor-pointer items-center gap-2 px-3 py-2 text-xs text-muted-foreground select-none">
        <ListOrderedIcon className="size-3.5 text-accent-foreground" />
        {entries.length} queued {entries.length === 1 ? "message" : "messages"}
      </summary>
      <ul
        aria-label="Queued messages"
        className="max-h-32 overflow-y-auto overscroll-contain px-1.5 pb-1.5"
      >
        {entries.map((entry) => (
          <li
            className="flex min-w-0 items-center gap-2 rounded-lg bg-card/80 px-2 py-1 text-xs"
            key={entry.id}
          >
            <span className="shrink-0 text-[10px] text-accent-foreground">
              {entry.kind === "steer" ? "Steer" : "Follow-up"}
            </span>
            <span className="min-w-0 flex-1 truncate" title={entry.text}>
              {entry.text || `${entry.attachmentCount} image attachments`}
            </span>
            <Button
              variant="ghost"
              size="icon-xs"
              disabled={pending !== null}
              aria-label="Edit queued message"
              title="Move to composer"
              onClick={() => {
                void remove(entry.id, true);
              }}
            >
              <PencilIcon />
            </Button>
            <Button
              variant="ghost"
              size="icon-xs"
              disabled={pending !== null}
              aria-label="Remove queued message"
              title="Remove from queue"
              onClick={() => {
                void remove(entry.id, false);
              }}
            >
              <XIcon />
            </Button>
          </li>
        ))}
      </ul>
    </details>
  );
});
