// Maps a single ChatState item to its row content. Chat primitives
// (Message/Bubble/Marker/Trace) compose the rows; special flows (permission,
// ask) render as cards. Row positioning/spacing is owned by ChatArea.

import { AskCard } from "@renderer/components/chat/ask-card";
import { Markdown } from "@renderer/components/chat/markdown";
import { PermissionCard } from "@renderer/components/chat/permission-card";
import { ToolCard } from "@renderer/components/chat/tool-card";
import { Bubble, BubbleContent } from "@renderer/components/ui/bubble";
import { Button } from "@renderer/components/ui/button";
import {
  Marker,
  MarkerIcon,
  MarkerContent,
} from "@renderer/components/ui/marker";
import { Message, MessageContent } from "@renderer/components/ui/message";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceIcon,
  TraceLine,
} from "@renderer/components/ui/trace";
import type { ChatItem } from "@renderer/lib/chat-state";
import { usePreferences } from "@renderer/lib/preferences";
import type { PermissionResponse } from "@shared/ipc-types";
import { AlertTriangleIcon, CopyIcon, InfoIcon } from "lucide-react";
import { memo } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { withoutInternalBlocks } from "../../../../../../yukino/src/utils/chat-display.js";

function AssistantRow({
  text,
  thinking,
  streaming,
}: {
  text: string;
  thinking: string;
  streaming: boolean;
}): React.JSX.Element {
  const { t } = useTranslation();

  // The thinking trace is only "in progress" while the model is still
  // thinking — the moment text starts streaming, thinking is done.
  const thinkingActive = streaming && !text;
  const { display } = usePreferences();
  return (
    <Message role="group" aria-label="Yukino">
      <MessageContent className="gap-1.5">
        {thinking && display.show_thinking ? (
          <Trace>
            <TraceCollapsible>
              <TraceCollapsibleTrigger>
                <TraceLine status={thinkingActive ? "running" : undefined}>
                  <TraceIcon>
                    {thinkingActive ? <Spinner /> : <InfoIcon />}
                  </TraceIcon>
                  <span data-slot="trace-title" className="text-xs">
                    {t("chat.thinking")}
                  </span>
                </TraceLine>
              </TraceCollapsibleTrigger>
              <TraceCollapsibleContent className="max-h-64 overflow-auto font-mono text-xs whitespace-pre-wrap">
                {thinking}
              </TraceCollapsibleContent>
            </TraceCollapsible>
          </Trace>
        ) : null}
        {text ? <Markdown text={text} streaming={streaming} /> : null}
        {streaming && !text && !thinking ? (
          <span className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner />
          </span>
        ) : null}
        {text && !streaming ? (
          <Button
            className="self-start text-muted-foreground hover:text-accent-foreground"
            size="icon-sm"
            variant="ghost"
            aria-label={t("chat.copy")}
            title={t("chat.copy")}
            onClick={() => {
              void navigator.clipboard
                .writeText(text)
                .then(() => {
                  toast.success(t("chat.copied"));
                })
                .catch((cause: unknown) => {
                  toast.error(String(cause));
                });
            }}
          >
            <CopyIcon />
          </Button>
        ) : null}
      </MessageContent>
    </Message>
  );
}

function UserRow({ text }: { text: string }): React.JSX.Element {
  const { t } = useTranslation();

  return (
    <Message align="end" role="group" aria-label={t("chat.you")}>
      <MessageContent>
        <Bubble variant="muted" align="end">
          <BubbleContent className="rounded-2xl px-3.5 leading-[1.55] wrap-anywhere whitespace-pre-wrap">
            {text}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}

export const ChatItemRow = memo(function ChatItemRow({
  item,
  onRespondPermission,
  onRespondAsk,
}: {
  item: ChatItem;
  onRespondPermission: (id: string, response: PermissionResponse) => void;
  onRespondAsk: (id: string, answers: Record<string, string>) => void;
}): React.JSX.Element {
  const { t } = useTranslation();
  switch (item.kind) {
    case "user":
      return <UserRow text={item.text} />;

    case "assistant":
      return (
        <AssistantRow
          text={withoutInternalBlocks(item.text, item.streaming)}
          thinking={withoutInternalBlocks(item.thinking, item.streaming)}
          streaming={item.streaming}
        />
      );

    case "tool":
      return <ToolCard item={item} />;

    case "system":
      return item.markdown ? (
        <div className="w-full rounded-lg border border-border bg-card px-4 py-3 text-xs text-muted-foreground">
          <Markdown text={item.text} streaming={false} />
        </div>
      ) : (
        <Marker>
          <MarkerIcon>
            <InfoIcon />
          </MarkerIcon>
          <MarkerContent className="text-xs whitespace-pre-wrap">
            {item.text}
          </MarkerContent>
        </Marker>
      );

    case "error":
      return (
        <Marker>
          <MarkerIcon>
            <AlertTriangleIcon className="text-destructive" />
          </MarkerIcon>
          <MarkerContent className="text-xs whitespace-pre-wrap text-destructive">
            {item.text}
          </MarkerContent>
        </Marker>
      );

    case "retry":
    case "marker":
      return (
        <Marker variant="separator">
          <MarkerContent className="text-xs">
            {item.kind === "retry"
              ? t("app.retrying", {
                  seconds: item.seconds,
                  reason: item.reason,
                })
              : item.text}
          </MarkerContent>
        </Marker>
      );

    case "permission":
      return (
        <div className="flex justify-center">
          <PermissionCard item={item} onRespond={onRespondPermission} />
        </div>
      );

    case "ask":
      return (
        <div className="flex justify-center">
          <AskCard item={item} onRespond={onRespondAsk} />
        </div>
      );
  }
});
