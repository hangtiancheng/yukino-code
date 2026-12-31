import { ArrowDownIcon } from "lucide-react";
import { memo } from "react";

import { AskUserDialog } from "#/components/ask-user-dialog.js";
import { AssistantMessage } from "#/components/assistant-message.js";
import { DoneIndicator } from "#/components/done-indicator.js";
import { ErrorMessage } from "#/components/error-message.js";
import { PermissionDialog } from "#/components/permission-dialog.js";
import { SystemMessage } from "#/components/system-message.js";
import { ThinkingBlock } from "#/components/thinking-block.js";
import { ToolBlock } from "#/components/tool-block.js";
import { Button } from "#/components/ui/button.js";
import { ScrollArea } from "#/components/ui/scroll-area.js";
import { UserMessage } from "#/components/user-message.js";
import { Welcome, type WelcomeInfo } from "#/components/welcome.js";
import { useAutoScroll } from "#/hooks/use-auto-scroll.js";
import { isPendingRequest, type ChatItem } from "#/types.js";

interface MessageListProps {
  items: ChatItem[];
  revision: number;
  /** Session snapshot for the empty-state panel. */
  welcome: WelcomeInfo;
  onRespondPermission: (
    id: string,
    response: "allow" | "deny" | "allowAlways",
  ) => void;
  onAnswerAsk: (id: string, answers: Record<string, string>) => void;
}

export const MessageList = memo(function MessageList({
  items,
  revision,
  welcome,
  onRespondPermission,
  onAnswerAsk,
}: MessageListProps) {
  const { scrollRef, contentRef, atBottom, scrollToBottom } = useAutoScroll(
    `${welcome.session}:${String(revision)}`,
  );
  const pending = items.find(isPendingRequest);
  const showWelcome =
    !pending &&
    items.every(
      (item) =>
        item.kind === "askUser" ||
        item.kind === "permission" ||
        (item.kind === "system" && !item.markdown),
    );

  return (
    <div className="relative min-h-0 flex-1">
      <ScrollArea
        className="h-full"
        viewportRef={scrollRef}
        viewportProps={{
          role: "log",
          "aria-label": "Conversation",
          "aria-live": "polite",
          tabIndex: 0,
          className: "overscroll-contain focus-visible:-outline-offset-2",
        }}
      >
        <div
          ref={contentRef}
          className={`transcript chat-width py-3 sm:py-5 ${showWelcome ? "flex min-h-full flex-col" : ""}`}
        >
          {items.map((item) => (
            <MessageRow
              key={item.id}
              item={item}
              connected={welcome.connection === "connected"}
              onRespondPermission={onRespondPermission}
              onAnswerAsk={onAnswerAsk}
            />
          ))}
          {showWelcome && <Welcome {...welcome} />}
        </div>
      </ScrollArea>
      <div className="pointer-events-none absolute inset-x-0 bottom-3 z-10 flex justify-center gap-2">
        {pending && (!atBottom || pending !== items.at(-1)) && (
          <Button
            type="button"
            onClick={() => {
              const section = document.getElementById(pending.id);
              section?.scrollIntoView({ block: "start" });
              section?.focus({ preventScroll: true });
            }}
            className="pointer-events-auto h-9 cursor-pointer rounded-full border border-accent/40 bg-panel px-3 text-xs text-accent shadow-md"
          >
            Review pending request
          </Button>
        )}
        {!atBottom && items.length > 0 && (
          <Button
            type="button"
            onClick={scrollToBottom}
            aria-label="Scroll to the latest message"
            title="Scroll to the latest message"
            className="pointer-events-auto size-9 cursor-pointer rounded-full border border-border bg-panel text-muted shadow-md transition-colors hover:text-bright"
          >
            <ArrowDownIcon aria-hidden="true" />
          </Button>
        )}
      </div>
    </div>
  );
});

const MessageRow = memo(function MessageRow({
  item,
  connected,
  onRespondPermission,
  onAnswerAsk,
}: Pick<MessageListProps, "onRespondPermission" | "onAnswerAsk"> & {
  item: ChatItem;
  connected: boolean;
}) {
  const live =
    (item.kind === "assistant" && item.streaming) ||
    (item.kind === "tool" && item.status === "running") ||
    (item.kind === "thinking" && !item.done) ||
    isPendingRequest(item);
  const content = (() => {
    switch (item.kind) {
      case "user":
        return <UserMessage key={item.id} content={item.content} />;
      case "assistant":
        return (
          <AssistantMessage
            key={item.id}
            content={item.content}
            streaming={item.streaming}
          />
        );
      case "system":
        return (
          <SystemMessage
            key={item.id}
            content={item.content}
            markdown={item.markdown}
          />
        );
      case "error":
        return <ErrorMessage key={item.id} content={item.content} />;
      case "thinking":
        return (
          <div className="px-1">
            <ThinkingBlock
              key={item.id}
              text={item.content}
              label={item.done ? "Thought" : "Thinking…"}
              streaming={!item.done}
            />
          </div>
        );
      case "tool":
        return <ToolBlock key={item.id} item={item} />;
      case "permission":
        return (
          <PermissionDialog
            key={item.id}
            item={item}
            connected={connected}
            onRespond={onRespondPermission}
          />
        );
      case "askUser":
        return (
          <AskUserDialog
            key={item.id}
            item={item}
            connected={connected}
            onAnswer={onAnswerAsk}
          />
        );
      case "done":
        return <DoneIndicator key={item.id} elapsed={item.elapsed} />;
      default:
        return null;
    }
  })();
  return (
    <article className={live ? "" : "transcript-entry"}>{content}</article>
  );
});
