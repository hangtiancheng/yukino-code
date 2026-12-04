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
import { toast } from "sonner";

function AssistantRow({
  text,
  thinking,
  streaming,
}: {
  text: string;
  thinking: string;
  streaming: boolean;
}): React.JSX.Element {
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
                    Thinking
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
          <span className="text-muted-foreground flex items-center gap-2 text-sm">
            <Spinner />
          </span>
        ) : null}
        {text && !streaming ? (
          <Button
            className="text-muted-foreground hover:text-accent-foreground self-start"
            size="icon-sm"
            variant="ghost"
            aria-label="Copy reply"
            title="Copy reply"
            onClick={() => {
              void navigator.clipboard
                .writeText(text)
                .then(() => {
                  toast.success("Copied");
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
  return (
    <Message align="end" role="group" aria-label="You">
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
  switch (item.kind) {
    case "user":
      return <UserRow text={item.text} />;

    case "assistant":
      return (
        <AssistantRow
          text={item.text}
          thinking={item.thinking}
          streaming={item.streaming}
        />
      );

    case "tool":
      return <ToolCard item={item} />;

    case "system":
      return item.markdown ? (
        <div className="text-muted-foreground border-border bg-card w-full rounded-lg border px-4 py-3 text-xs">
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
          <MarkerContent className="text-destructive text-xs whitespace-pre-wrap">
            {item.text}
          </MarkerContent>
        </Marker>
      );

    case "marker":
      return (
        <Marker variant="separator">
          <MarkerContent className="text-xs">{item.text}</MarkerContent>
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
