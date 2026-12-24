import type { AgentPreferences, AgentState } from "@shared/agent-types";
import type {
  BridgeEvent,
  HistoryMessage,
  PermissionRequestPayload,
  PermissionResponse,
  AskRequestPayload,
  UsagePayload,
  InitState,
  SessionSummary,
  McpApp,
  ToolContentBlock,
} from "@shared/ipc-types";

import { displayMessage } from "../../../../../yukino/src/utils/chat-display.js";

function rowId(prefix: string, index: number): string {
  return `${prefix}-${index}`;
}

export type ChatItem =
  | { kind: "user"; id: string; text: string }
  | {
      kind: "assistant";
      id: string;
      text: string;
      thinking: string;
      streaming: boolean;
    }
  | {
      kind: "tool";
      id: string;
      toolId: string;
      toolName: string;
      args: Record<string, unknown>;
      output: string | null;
      mcpApp?: McpApp;
      contentBlocks?: ToolContentBlock[];
      isError: boolean;
      elapsed: number | null;
      running: boolean;
    }
  | { kind: "system"; id: string; text: string; markdown: boolean }
  | { kind: "error"; id: string; text: string }
  | { kind: "marker"; id: string; text: string }
  | { kind: "retry"; id: string; seconds: number; reason: string }
  | {
      kind: "permission";
      id: string;
      payload: PermissionRequestPayload;
      response: PermissionResponse | null;
    }
  | {
      kind: "ask";
      id: string;
      payload: AskRequestPayload;
      answered: boolean;
    };

export interface ChatState {
  preferences: AgentPreferences | null;
  queue: AgentState["queue"];
  items: ChatItem[];
  historyVersion: number;
  approvals: Extract<ChatItem, { kind: "permission" | "ask" }>[];
  streaming: boolean;
  usage: UsagePayload | null;
  init: InitState | null;
  initializing: boolean;
  sessions: SessionSummary[] | null;
  /** Session currently loaded in the chat surface (for sidebar highlight). */
  activeSessionId: string | null;
  /** Tool-call ids of live subagents (for the activity indicator). */
  activeSubagents: number;
}

export const initialChatState: ChatState = {
  preferences: null,
  queue: [],
  items: [],
  historyVersion: 0,
  approvals: [],
  streaming: false,
  usage: null,
  init: null,
  initializing: true,
  sessions: null,
  activeSessionId: null,
  activeSubagents: 0,
};

type ChatAction =
  | { type: "event"; event: BridgeEvent }
  | { type: "set_sessions"; sessions: SessionSummary[] | null }
  | { type: "clear_items" }
  | { type: "set_initializing"; value: boolean };

function appendAssistant(state: ChatState): ChatState {
  const item: ChatItem = {
    kind: "assistant",
    id: rowId("a", state.items.length),
    text: "",
    thinking: "",
    streaming: true,
  };
  return { ...state, items: [...state.items, item] };
}

function mapLast(
  items: ChatItem[],
  fn: (item: ChatItem) => ChatItem,
): ChatItem[] {
  const last = items[items.length - 1];
  if (!last) {
    return items;
  }
  return [...items.slice(0, -1), fn(last)];
}

function applyEvent(state: ChatState, event: BridgeEvent): ChatState {
  switch (event.type) {
    case "preferences":
      return { ...state, preferences: event.data };
    case "queue_changed":
      return { ...state, queue: event.data };
    case "user_input": {
      const text = displayMessage(event.data.text);
      if (!text) {
        return state;
      }
      return {
        ...state,
        items: [...state.items, { kind: "user", id: event.data.id, text }],
      };
    }
    case "plan_approval":
    case "workspace_changed":
    case "open_settings":
    case "open_runtime":
    case "runtime_changed":
    case "sessions_changed":
      return state;
    case "init_state":
      return {
        ...state,
        init: event.data,
        initializing: false,
        activeSessionId: event.data.ok ? event.data.sessionId : null,
      };

    case "tool_output":
      return {
        ...state,
        items: state.items.map((item) =>
          item.kind === "tool" && item.toolId === event.data.toolId
            ? {
                ...item,
                output: `${item.output ?? ""}${event.data.output}`.slice(
                  -100_000,
                ),
              }
            : item,
        ),
      };

    case "run_state":
      return {
        ...state,
        streaming: event.data.streaming,
        items: event.data.streaming
          ? state.items
          : state.items.map((item) =>
              item.kind === "tool" && item.running
                ? { ...item, running: false }
                : item.kind === "assistant" && item.streaming
                  ? { ...item, streaming: false }
                  : item,
            ),
      };

    case "stream_text": {
      const last = state.items[state.items.length - 1];
      if (last?.kind === "assistant" && last.streaming) {
        return {
          ...state,
          items: mapLast(state.items, (item) =>
            item.kind === "assistant"
              ? { ...item, text: item.text + event.data.text }
              : item,
          ),
        };
      }
      const next = appendAssistant(state);
      return {
        ...next,
        items: mapLast(next.items, (item) =>
          item.kind === "assistant" ? { ...item, text: event.data.text } : item,
        ),
      };
    }

    case "thinking_text": {
      const last = state.items[state.items.length - 1];
      if (last?.kind === "assistant" && last.streaming) {
        return {
          ...state,
          items: mapLast(state.items, (item) =>
            item.kind === "assistant"
              ? { ...item, thinking: item.thinking + event.data.text }
              : item,
          ),
        };
      }
      const next = appendAssistant(state);
      return {
        ...next,
        items: mapLast(next.items, (item) =>
          item.kind === "assistant"
            ? { ...item, thinking: event.data.text }
            : item,
        ),
      };
    }

    case "tool_use": {
      // A tool call closes any open streaming assistant text block.
      const closed = state.items.map((item) =>
        item.kind === "assistant" && item.streaming
          ? { ...item, streaming: false }
          : item,
      );
      return {
        ...state,
        items: [
          ...closed,
          {
            kind: "tool",
            id: rowId("tool", state.items.length),
            toolId: event.data.toolId,
            toolName: event.data.toolName,
            args: event.data.args,
            output: null,
            isError: false,
            elapsed: null,
            running: true,
          },
        ],
      };
    }

    case "tool_result":
      return {
        ...state,
        items: state.items.map((item) =>
          item.kind === "tool" && item.toolId === event.data.toolId
            ? {
                ...item,
                output: event.data.output,
                mcpApp: event.data.mcpApp,
                contentBlocks: event.data.contentBlocks,
                isError: event.data.isError,
                elapsed: event.data.elapsed,
                running: false,
              }
            : item,
        ),
      };

    case "turn_complete":
    case "loop_complete":
      return state.items.some(
        (item) => item.kind === "assistant" && item.streaming,
      )
        ? {
            ...state,
            items: state.items.map((item) =>
              item.kind === "assistant" && item.streaming
                ? { ...item, streaming: false }
                : item,
            ),
          }
        : state;

    case "usage":
      return { ...state, usage: event.data };

    case "error":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "error",
            id: rowId("err", state.items.length),
            text: event.data.message,
          },
        ],
      };

    case "system": {
      const text = displayMessage(event.data.message);
      return text
        ? {
            ...state,
            items: [
              ...state.items,
              {
                kind: "system",
                id: rowId("sys", state.items.length),
                text,
                markdown: event.data.markdown ?? false,
              },
            ],
          }
        : state;
    }
    case "compact":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "marker",
            id: rowId("mk", state.items.length),
            text: event.data.message,
          },
        ],
      };

    case "retry":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "retry",
            id: rowId("mk", state.items.length),
            seconds: Math.round(event.data.delay / 1000),
            reason: event.data.reason,
          },
        ],
      };

    case "permission_request": {
      const item = {
        kind: "permission",
        id: rowId("perm", state.items.length),
        payload: event.data,
        response: null,
      } as const;
      return {
        ...state,
        items: [...state.items, item],
        approvals: [...state.approvals, item],
      };
    }

    case "permission_resolved":
      return {
        ...state,
        items: state.items.map((item) =>
          item.kind === "permission" && item.payload.id === event.data.id
            ? { ...item, response: event.data.response }
            : item,
        ),
        approvals: state.approvals.filter(
          (item) =>
            item.kind !== "permission" || item.payload.id !== event.data.id,
        ),
      };

    case "ask_request": {
      const item = {
        kind: "ask",
        id: event.data.id,
        payload: event.data,
        answered: false,
      } as const;
      return {
        ...state,
        items:
          event.data.purpose === "project_trust"
            ? state.items
            : [...state.items, item],
        approvals: [...state.approvals, item],
      };
    }

    case "ask_resolved":
      return {
        ...state,
        items: state.items.map((item) =>
          item.kind === "ask" && item.payload.id === event.data.id
            ? { ...item, answered: true }
            : item,
        ),
        approvals: state.approvals.filter(
          (item) => item.kind !== "ask" || item.payload.id !== event.data.id,
        ),
      };

    case "subagent":
      return event.data.type === "started"
        ? { ...state, activeSubagents: state.activeSubagents + 1 }
        : event.data.type === "finished"
          ? {
              ...state,
              activeSubagents: Math.max(0, state.activeSubagents - 1),
            }
          : state;

    case "session_changed":
      return { ...state, activeSessionId: event.data.sessionId, queue: [] };

    case "history":
      return {
        ...state,
        activeSessionId: event.data.sessionId,
        items: historyToItems(event.data.messages),
        approvals: [],
        historyVersion: state.historyVersion + 1,
        usage: null,
        activeSubagents: 0,
      };
  }
}

function historyToItems(messages: HistoryMessage[]): ChatItem[] {
  // In the transcript format, tool results ride on the user-role message
  // that follows the assistant's tool_uses; index them globally by id.
  const resultsByToolUseId = new Map<
    string,
    { content: string; isError: boolean; contentBlocks?: ToolContentBlock[] }
  >();
  for (const message of messages) {
    for (const result of message.toolResults ?? []) {
      resultsByToolUseId.set(result.toolUseId, result);
    }
  }

  const items: ChatItem[] = [];
  for (const message of messages) {
    if (message.userBash) {
      const bash = message.userBash;
      items.push({
        kind: "user",
        id: rowId("u", items.length),
        text: `${bash.excludeFromContext ? "!!" : "!"}${bash.command}`,
      });
      items.push({
        kind: "tool",
        id: rowId("tool", items.length),
        toolId: rowId("bash", items.length),
        toolName: "Bash",
        args: { command: bash.command },
        output: bash.output,
        isError: bash.isError,
        elapsed: bash.elapsed,
        running: false,
      });
      continue;
    }
    const content = displayMessage(message.content);
    if (message.role === "user") {
      // Skip tool-result carriers; only genuine user prompts render.
      if (content && !message.toolResults?.length) {
        items.push({
          kind: "user",
          id: rowId("u", items.length),
          text: content,
        });
      }
      continue;
    }
    if (message.role === "assistant") {
      if (message.thinking || content) {
        items.push({
          kind: "assistant",
          id: rowId("a", items.length),
          text: content,
          thinking: message.thinking ?? "",
          streaming: false,
        });
      }
      for (const use of message.toolUses ?? []) {
        const result = resultsByToolUseId.get(use.toolUseId);
        items.push({
          kind: "tool",
          id: rowId("tool", items.length),
          toolId: use.toolUseId,
          toolName: use.toolName,
          args: use.arguments,
          output: result?.content ?? null,
          contentBlocks: result?.contentBlocks,
          isError: result?.isError ?? false,
          elapsed: null,
          running: false,
        });
      }
    }
  }
  return items;
}

export function chatReducer(state: ChatState, action: ChatAction): ChatState {
  switch (action.type) {
    case "event":
      return applyEvent(state, action.event);
    case "set_sessions":
      return { ...state, sessions: action.sessions ?? state.sessions ?? [] };
    case "clear_items":
      return {
        ...state,
        items: [],
        approvals: [],
        historyVersion: state.historyVersion + 1,
        usage: null,
        activeSubagents: 0,
      };
    case "set_initializing":
      return { ...state, initializing: action.value };
  }
}
