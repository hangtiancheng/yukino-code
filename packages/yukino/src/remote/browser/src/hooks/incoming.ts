import type { ServerMessage } from "#/types.js";

export function incomingMessages(dispatch: (message: ServerMessage) => void) {
  const incoming: ServerMessage[] = [];
  let incomingFrame: number | undefined;
  const flushIncoming = () => {
    if (incomingFrame !== undefined) {
      cancelAnimationFrame(incomingFrame);
      incomingFrame = undefined;
    }
    for (const message of incoming.splice(0)) {
      dispatch(message);
    }
  };
  const receive = (message: ServerMessage) => {
    if (
      message.type !== "stream_text" &&
      message.type !== "thinking_text" &&
      message.type !== "tool_output"
    ) {
      flushIncoming();
      dispatch(message);
      return;
    }
    const last = incoming.at(-1);
    if (
      (message.type === "stream_text" && last?.type === "stream_text") ||
      (message.type === "thinking_text" && last?.type === "thinking_text")
    ) {
      last.data.text += message.data.text;
    } else if (
      message.type === "tool_output" &&
      last?.type === "tool_output" &&
      last.data.toolId === message.data.toolId
    ) {
      last.data.output = message.data.output;
    } else {
      incoming.push(message);
    }
    incomingFrame ??= requestAnimationFrame(flushIncoming);
  };

  return {
    receive,
    flush: flushIncoming,
    discard() {
      if (incomingFrame !== undefined) {
        cancelAnimationFrame(incomingFrame);
      }
      incoming.length = 0;
    },
  };
}
