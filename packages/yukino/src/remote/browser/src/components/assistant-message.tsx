import { Markdown } from "#/components/markdown.js";
import { StreamingCursor } from "#/components/streaming-cursor.js";
import { ThinkingBlock } from "#/components/thinking-block.js";
import { isOpenThinking, splitThinking, stripThinkOpen } from "#/lib/format.js";
import { withoutInternalBlocks, hasMessageText } from "@/utils/chat-display.js";

export function AssistantMessage({
  content: raw,
  streaming,
}: {
  content: string;
  streaming: boolean;
}) {
  const content = withoutInternalBlocks(raw, streaming);
  if (!hasMessageText(content)) {
    return null;
  }
  const { thinking, body } = splitThinking(content);
  const showOpenThinking = streaming && isOpenThinking(content);
  const visibleBody = showOpenThinking ? "" : thinking ? body : content;
  return (
    <div className="my-4 px-1">
      <div className="mb-2 flex items-center gap-1.5 text-sm font-semibold text-bright">
        <span className="brand-mark -ml-1 size-6" aria-hidden="true" />
        Yukino
      </div>
      {thinking && <ThinkingBlock text={thinking} label="Thought" />}
      {showOpenThinking && (
        <ThinkingBlock
          text={stripThinkOpen(content)}
          label="Thinking…"
          streaming
        />
      )}
      {visibleBody && <Markdown text={visibleBody} />}
      {streaming && <StreamingCursor />}
    </div>
  );
}
