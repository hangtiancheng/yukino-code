import type { ServerMessage } from "#/types.js";
import { displayMessage, withoutInternalBlocks } from "@/utils/chat-display.js";

export function incomingMessages(dispatch: (message: ServerMessage) => void) {
  function deliver(message: ServerMessage) {
    if (message.type === "replay_user" || message.type === "replay_assistant") {
      const content = displayMessage(message.data.content);
      if (content) {
        dispatch({ ...message, data: { content } });
      }
      return;
    }
    if (
      message.type === "steering_delivered" ||
      message.type === "steering_queued"
    ) {
      const text = displayMessage(message.data.text);
      if (text) {
        dispatch({ ...message, data: { text } });
      }
      return;
    }
    if (message.type === "system") {
      const text = displayMessage(message.data.message);
      if (text) {
        dispatch({ ...message, data: { ...message.data, message: text } });
      }
      return;
    }
    if (message.type === "session_tree") {
      const rows = message.data.rows.flatMap((row) => {
        const label = displayMessage(row.label);
        return label ? [{ ...row, label }] : [];
      });
      dispatch({ ...message, data: { ...message.data, rows } });
      return;
    }
    if (message.type === "followups") {
      dispatch({
        ...message,
        data: { list: message.data.list.map(displayMessage).filter(Boolean) },
      });
      return;
    }
    if (message.type === "input_prefill") {
      dispatch({
        ...message,
        data: { content: withoutInternalBlocks(message.data.content) },
      });
      return;
    }
    if (message.type === "history") {
      dispatch({
        ...message,
        data: {
          entries: message.data.entries
            .map((text) => withoutInternalBlocks(text))
            .filter(Boolean),
        },
      });
      return;
    }
    dispatch(message);
  }

  const incoming: ServerMessage[] = [];
  let incomingFrame: number | undefined;
  const flushIncoming = () => {
    if (incomingFrame !== undefined) {
      cancelAnimationFrame(incomingFrame);
      incomingFrame = undefined;
    }
    for (const message of incoming.splice(0)) {
      deliver(message);
    }
  };
  const receive = (message: ServerMessage) => {
    if (
      message.type !== "stream_text" &&
      message.type !== "thinking_text" &&
      message.type !== "tool_output"
    ) {
      flushIncoming();
      deliver(message);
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
