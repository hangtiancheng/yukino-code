// Virtualized chat surface built on @tanstack/react-virtual. The scroll
// viewport spans the chat pane while rows share the composer's reading width.
// Auto-scroll sticks to the bottom while the user hasn't scrolled away, so
// streaming output keeps the view pinned without fighting the user.

import { ChatItemRow } from "@renderer/components/chat/chat-item";
import { Button } from "@renderer/components/ui/button";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@renderer/components/ui/tooltip";
import type { ChatItem } from "@renderer/lib/chat-state";
import { usePreferences } from "@renderer/lib/preferences";
import type { PermissionResponse } from "@shared/ipc-types";
import { useVirtualizer } from "@tanstack/react-virtual";
import { cn } from "cn";
import { ArrowDownIcon } from "lucide-react";
import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

/** Distance from the bottom (px) that still counts as "following". */
const STICK_THRESHOLD = 32;

function rowSpacing(item: ChatItem, prev: ChatItem | null): string {
  if (item.kind === "tool") {
    return prev?.kind === "tool" ? "pb-0.5" : "pt-1.5 pb-0.5";
  }
  if (item.kind === "user") {
    return "pt-4 pb-2";
  }
  return item.kind === "assistant" ? "py-2" : "py-1";
}

function StreamingIndicator({
  subagents,
}: {
  subagents: number;
}): React.JSX.Element {
  const { t } = useTranslation();

  return (
    <div className="flex items-center gap-2 py-2 text-xs text-muted-foreground">
      <Spinner />
      {subagents > 0
        ? t("chat.agents", { count: subagents })
        : t("common.running")}
    </div>
  );
}

export function ChatArea({
  items,
  streaming,
  activeSubagents,
  onRespondPermission,
  onRespondAsk,
}: {
  items: ChatItem[];
  streaming: boolean;
  activeSubagents: number;
  onRespondPermission: (id: string, response: PermissionResponse) => void;
  onRespondAsk: (id: string, answers: Record<string, string>) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const { display } = usePreferences();
  const scrollRef = useRef<HTMLDivElement>(null);
  const stickRef = useRef(true);
  const [atBottom, setAtBottom] = useState(true);

  // The streaming indicator rides along as a trailing virtual row — but only
  // when the last row isn't already rendering its own loading visual
  // (a streaming assistant row shows Thinking/pending, a running tool row
  // shows its own spinner). Otherwise the "Running…" indicator would spin
  // alongside them.
  const lastItem = items[items.length - 1];
  const lastRowBusy =
    (lastItem?.kind === "assistant" && lastItem.streaming) ||
    (lastItem?.kind === "tool" && lastItem.running);
  const showIndicator = streaming && !lastRowBusy;
  const rowCount = items.length + (showIndicator ? 1 : 0);

  const virtualizer = useVirtualizer({
    count: rowCount,
    // History replacement remounts the list. Streaming updates keep row indexes stable.
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 120,
    overscan: 6,
  });

  const totalSize = virtualizer.getTotalSize();
  useLayoutEffect(() => {
    const el = scrollRef.current;
    if (el && stickRef.current) {
      el.scrollTop = el.scrollHeight;
    }
  }, [totalSize, rowCount]);

  const handleScroll = useCallback(() => {
    const el = scrollRef.current;
    if (!el) {
      return;
    }
    const stick =
      el.scrollHeight - el.scrollTop - el.clientHeight < STICK_THRESHOLD;
    stickRef.current = stick;
    setAtBottom(stick);
  }, []);

  const scrollToBottom = useCallback(() => {
    stickRef.current = true;
    setAtBottom(true);
    scrollRef.current?.scrollTo({
      top: scrollRef.current.scrollHeight,
      behavior: "smooth",
    });
  }, []);

  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={scrollRef}
        onScroll={handleScroll}
        role="log"
        aria-label={t("chat.messages")}
        className="min-h-0 flex-1 scrollbar-thin overflow-y-auto overscroll-contain"
      >
        <div className="relative w-full" style={{ height: totalSize + 12 }}>
          {virtualizer.getVirtualItems().map((vrow) => {
            const isIndicator = showIndicator && vrow.index === items.length;
            const item = isIndicator ? null : items[vrow.index];
            const prev =
              !isIndicator && vrow.index > 0 ? items[vrow.index - 1] : null;
            return (
              <div
                key={isIndicator ? "__streaming__" : item?.id}
                data-index={vrow.index}
                ref={virtualizer.measureElement}
                className="absolute top-0 left-0 w-full"
                style={{ transform: `translateY(${vrow.start}px)` }}
              >
                <div
                  className="conversation-column"
                  style={{ paddingBlock: display.output_padding * 4 }}
                >
                  {isIndicator ? (
                    <StreamingIndicator subagents={activeSubagents} />
                  ) : item ? (
                    <div className={rowSpacing(item, prev)}>
                      <ChatItemRow
                        item={item}
                        onRespondPermission={onRespondPermission}
                        onRespondAsk={onRespondAsk}
                      />
                    </div>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              variant="secondary"
              size="icon-sm"
              onClick={scrollToBottom}
              tabIndex={atBottom ? -1 : 0}
              style={{ bottom: 12 }}
              className={cn(
                "absolute inset-x-1/2 -translate-x-1/2 rounded-full border-border bg-background transition-[opacity,scale] duration-200",
                atBottom
                  ? "pointer-events-none scale-95 opacity-0"
                  : "opacity-100",
              )}
            />
          }
        >
          <ArrowDownIcon />
          <span className="sr-only">{t("chat.latest")}</span>
        </TooltipTrigger>
        <TooltipContent>{t("chat.latest")}</TooltipContent>
      </Tooltip>
    </div>
  );
}
