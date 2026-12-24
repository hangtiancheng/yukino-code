import { useCallback, useReducer } from "react";

import { MAX_CHAT_ITEMS } from "#/constants.js";
import type {
  AskUserItem,
  BackgroundTaskInfo,
  ChatItem,
  ConnectionStatus,
  FileCompleteResponsePayload,
  ImageResultPayload,
  ModelListPayload,
  PlanApprovalPayload,
  ProviderListPayload,
  RewindSnapshot,
  RuntimeStatus,
  ServerMessage,
  SessionSummary,
  SessionTreeRow,
  SlashCommand,
  SubagentInfo,
  TeammateInfo,
  ThinkingFormPayload,
  ThinkingItem,
  TodoUpdatePayload,
  ToolItem,
  UsagePayload,
} from "#/types.js";
import { isPendingRequest } from "#/types.js";
import { withoutInternalBlocks } from "@/utils/chat-display.js";

/** Monotonic id generator for newly created chat items. */
let idCounter = 0;

function nextId(prefix: string): string {
  idCounter += 1;
  return `${prefix}_${String(idCounter)}`;
}

function trimChatItems(state: ChatState): ChatState {
  if (state.items.length <= MAX_CHAT_ITEMS) {
    return state;
  }
  const cutoff = state.items.length - MAX_CHAT_ITEMS;
  const pending: ChatItem[] = [];
  let { currentAssistantId, currentThinkingId } = state;
  for (let index = 0; index < cutoff; index++) {
    const item = state.items[index];
    if (isPendingRequest(item)) {
      pending.push(item);
    } else if (item.id === currentAssistantId) {
      currentAssistantId = null;
    } else if (item.id === currentThinkingId) {
      currentThinkingId = null;
    }
  }
  if (pending.length === cutoff) {
    return state;
  }
  const tail = state.items.slice(cutoff);
  return {
    ...state,
    items: pending.length ? pending.concat(tail) : tail,
    currentAssistantId,
    currentThinkingId,
  };
}

export interface ChatState {
  items: ChatItem[];
  transcriptRevision: number;
  connection: ConnectionStatus;
  connectionRevision: number;
  session: string;
  cwd: string;
  commands: SlashCommand[];
  usage: UsagePayload | null;
  runtimeStatus: RuntimeStatus | null;
  streaming: boolean;
  /** Live status snapshot (model / permission mode / thinking level). */
  model: string;
  permissionMode: string;
  thinkingLevel: string;
  /** Steering messages queued for the in-flight run, not yet delivered. */
  steering: string[];
  /** Open plan approval request, if any. */
  planApproval: PlanApprovalPayload | null;
  projectTrust: AskUserItem | null;
  /** Open session picker list, if any. */
  sessions: SessionSummary[] | null;
  tree: SessionTreeRow[] | null;
  treeSummary: string | undefined;
  prefill: { content: string; revision: number };
  /** id of the assistant item currently receiving stream_text, if any. */
  currentAssistantId: string | null;
  /** id of the thinking item currently receiving thinking_text, if any. */
  currentThinkingId: string | null;
  /** Prompt history shared with the terminal (↑/↓ navigation). */
  history: string[];
  /** Live task-board snapshot (todo progress line). */
  todos: TodoUpdatePayload | null;
  /** Live subagent/fork activity (Agents panel). */
  subagents: SubagentInfo[];
  /** Background agent/shell tasks. */
  backgroundTasks: BackgroundTaskInfo[];
  /** In-process teammate states. */
  teammates: TeammateInfo[];
  /** Messages queued while steering was unavailable; replayed when idle. */
  followUps: string[];
  /** Active provider name (status payload). */
  provider: string;
  /** Thinking levels the active client supports. */
  thinkingLevels: string[];
  sandboxEnabled: boolean;
  sandboxAutoAllow: boolean;
  /** Open model picker state, if any. */
  modelPicker: ModelListPayload | null;
  /** Open provider dialog state, if any. */
  providerPicker: ProviderListPayload | null;
  /** Open rewind checkpoint list, if any. */
  rewindPicker: RewindSnapshot[] | null;
  /** Open thinking-level picker, if any. */
  thinkingPicker: ThinkingFormPayload | null;
  /** Latest @-mention completion response for the input. */
  fileMatches: FileCompleteResponsePayload | null;
  /** Settled image uploads awaiting consumption by the input. */
  imageResults: ImageResultPayload[];
}

export const initialState: ChatState = {
  items: [],
  transcriptRevision: 0,
  connection: "connecting",
  connectionRevision: 0,
  session: "",
  cwd: "",
  commands: [],
  usage: null,
  runtimeStatus: null,
  streaming: false,
  model: "",
  permissionMode: "",
  thinkingLevel: "",
  steering: [],
  planApproval: null,
  projectTrust: null,
  sessions: null,
  tree: null,
  treeSummary: undefined,
  prefill: { content: "", revision: 0 },
  currentAssistantId: null,
  currentThinkingId: null,
  history: [],
  todos: null,
  subagents: [],
  backgroundTasks: [],
  teammates: [],
  followUps: [],
  provider: "",
  thinkingLevels: [],
  sandboxEnabled: false,
  sandboxAutoAllow: false,
  modelPicker: null,
  providerPicker: null,
  rewindPicker: null,
  thinkingPicker: null,
  fileMatches: null,
  imageResults: [],
};

type Action =
  | { kind: "message"; message: ServerMessage }
  | { kind: "connection"; status: ConnectionStatus }
  | { kind: "closePlanApproval" }
  | { kind: "closeSessions" }
  | { kind: "closeTree" }
  | { kind: "closeModelPicker" }
  | { kind: "closeProviderPicker" }
  | { kind: "closeRewindPicker" }
  | { kind: "closeThinkingPicker" }
  | { kind: "openThinkingPicker" }
  | { kind: "appendHistory"; text: string }
  | { kind: "consumeImageResult"; clientId: string };

function updateStreamItem(
  items: ChatItem[],
  id: string,
  kind: "assistant" | "thinking",
  text?: string,
): ChatItem[] {
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i];
    if (item.kind !== kind || item.id !== id) {
      continue;
    }
    const next = items.slice();
    next[i] =
      text !== undefined
        ? { ...item, content: item.content + text }
        : item.kind === "assistant"
          ? { ...item, streaming: false }
          : { ...item, done: true };
    return next;
  }
  return items;
}

function toolIndex(
  items: ChatItem[],
  { toolName, toolId }: Pick<ToolItem, "toolName" | "toolId">,
): number {
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i];
    if (
      item.kind === "tool" &&
      item.toolId === toolId &&
      item.toolName === toolName
    ) {
      return i;
    }
  }
  return -1;
}

function finalizeCurrentThinking(state: ChatState): ChatState {
  if (state.currentThinkingId === null) {
    return state;
  }
  const id = state.currentThinkingId;
  return {
    ...state,
    currentThinkingId: null,
    items: updateStreamItem(state.items, id, "thinking"),
  };
}

function finalizeAssistant(state: ChatState): ChatState {
  if (state.currentAssistantId === null) {
    return state;
  }
  const id = state.currentAssistantId;
  return {
    ...state,
    currentAssistantId: null,
    items: updateStreamItem(state.items, id, "assistant"),
  };
}

function assertNever(value: never): never {
  throw new Error(`Unhandled reducer value: ${JSON.stringify(value)}`);
}

function applyMessage(state: ChatState, msg: ServerMessage): ChatState {
  switch (msg.type) {
    case "connected": {
      // Defensive: the server defers "connected" until the agent exists, so
      // session is normally non-empty; keep the guard for empty payloads.
      if (!msg.data.session) {
        return {
          ...state,
          cwd: msg.data.cwd || state.cwd,
          streaming: msg.data.streaming,
        };
      }
      return {
        ...state,
        session: msg.data.session,
        cwd: msg.data.cwd,
        streaming: msg.data.streaming,
      };
    }

    case "commands":
      return { ...state, commands: msg.data ?? [] };

    case "runtime_status":
      return { ...state, runtimeStatus: msg.data };

    case "status":
      return {
        ...state,
        model: msg.data.model,
        provider: msg.data.provider,
        permissionMode: msg.data.permissionMode,
        thinkingLevel: msg.data.thinkingLevel,
        thinkingLevels: msg.data.thinkingLevels,
        sandboxEnabled: msg.data.sandboxEnabled,
        sandboxAutoAllow: msg.data.sandboxAutoAllow,
      };

    case "session_tree":
      return { ...state, tree: msg.data.rows, treeSummary: msg.data.summary };
    case "input_prefill":
      return {
        ...state,
        prefill: {
          content: msg.data.content,
          revision: state.prefill.revision + 1,
        },
      };
    case "session_list":
      return { ...state, sessions: msg.data.sessions };

    case "plan_approval_closed":
      return state.planApproval?.id === msg.data.id
        ? { ...state, planApproval: null }
        : state;

    case "plan_approval_request":
      return { ...state, planApproval: msg.data };

    case "steering_queued":
      return { ...state, steering: [...state.steering, msg.data.text] };

    case "steering_delivered": {
      const index = state.steering.indexOf(msg.data.text);
      const steering =
        index === -1
          ? state.steering
          : state.steering.filter((_, i) => i !== index);
      return {
        ...state,
        steering,
        items: [
          ...state.items,
          { kind: "user", id: nextId("usr"), content: msg.data.text },
        ],
      };
    }

    case "system":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "system",
            id: nextId("sys"),
            content: msg.data.message,
            markdown: msg.data.markdown,
          },
        ],
      };

    case "clear":
      return {
        ...state,
        runtimeStatus: null,
        usage: null,
        transcriptRevision: state.transcriptRevision + 1,
        currentAssistantId: null,
        currentThinkingId: null,
        steering: [],
        followUps: [],
        planApproval: null,
        projectTrust: null,
        sessions: null,
        tree: null,
        treeSummary: undefined,
        todos: null,
        subagents: [],
        backgroundTasks: [],
        teammates: [],
        rewindPicker: null,
        items: [
          {
            kind: "system",
            id: nextId("sys"),
            content: "Conversation cleared.",
          },
        ],
      };

    case "command_done":
      return state;

    case "run_state": {
      if (msg.data.streaming) {
        return { ...state, streaming: true };
      }
      const next = finalizeCurrentThinking(finalizeAssistant(state));
      return { ...next, streaming: false, steering: [] };
    }

    case "replay_user":
      return {
        ...state,
        items: [
          ...state.items,
          { kind: "user", id: nextId("usr"), content: msg.data.content },
        ],
      };

    case "replay_assistant":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "assistant",
            id: nextId("ast"),
            content: msg.data.content,
            streaming: false,
          },
        ],
      };

    case "thinking_text": {
      if (state.currentThinkingId === null) {
        const id = nextId("thk");
        const item: ThinkingItem = {
          kind: "thinking",
          id,
          content: msg.data.text,
          done: false,
        };
        return {
          ...state,
          currentThinkingId: id,
          items: [...state.items, item],
        };
      }
      const id = state.currentThinkingId;
      return {
        ...state,
        items: updateStreamItem(state.items, id, "thinking", msg.data.text),
      };
    }

    case "stream_text": {
      let next = finalizeCurrentThinking(state);
      if (next.currentAssistantId === null) {
        const id = nextId("ast");
        next = {
          ...next,
          currentAssistantId: id,
          items: [
            ...next.items,
            { kind: "assistant", id, content: msg.data.text, streaming: true },
          ],
        };
      } else {
        const id = next.currentAssistantId;
        next = {
          ...next,
          items: updateStreamItem(next.items, id, "assistant", msg.data.text),
        };
      }
      return next;
    }

    case "stream_end":
      return finalizeAssistant(state);

    case "tool_use": {
      let next = finalizeCurrentThinking(state);
      next = finalizeAssistant(next);
      if (toolIndex(next.items, msg.data) >= 0) {
        return next;
      }
      const item: ToolItem = {
        kind: "tool",
        id: nextId("tool"),
        toolId: msg.data.toolId,
        toolName: msg.data.toolName,
        args: msg.data.args,
        status: "running",
        output: "",
        isError: false,
        elapsed: 0,
      };
      return { ...next, items: [...next.items, item] };
    }

    case "tool_result": {
      const index = toolIndex(state.items, msg.data);
      const existing = state.items[index];
      const item: ToolItem = {
        kind: "tool",
        id: existing?.id ?? nextId("tool"),
        args: existing?.kind === "tool" ? existing.args : null,
        ...msg.data,
        status: msg.data.isError ? "err" : "ok",
      };
      const items = state.items.slice();
      items[index < 0 ? items.length : index] = item;
      return { ...state, items };
    }

    case "workspace_response":
    case "mcp_app_response":
      return state;

    case "permission_request":
      if (state.items.some((item) => item.id === msg.data.id)) {
        return state;
      }
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "permission",
            id: msg.data.id,
            toolName: msg.data.toolName,
            description: msg.data.description,
            rememberPatterns: msg.data.rememberPatterns,
            responded: false,
            response: null,
          },
        ],
      };

    case "ask_user": {
      const { id, questions, purpose } = msg.data;
      const ask: AskUserItem = {
        kind: "askUser",
        id,
        questions,
        status: "pending",
      };
      if (purpose === "project_trust") {
        return state.projectTrust?.id === id
          ? state
          : { ...state, projectTrust: ask };
      }
      if (state.items.some((item) => item.id === id)) {
        return state;
      }
      return { ...state, items: [...state.items, ask] };
    }

    case "interaction_snapshot": {
      const pending = new Set(msg.data.pendingIds);
      return {
        ...state,
        projectTrust:
          state.projectTrust && pending.has(state.projectTrust.id)
            ? state.projectTrust
            : null,
        planApproval:
          state.planApproval?.id === msg.data.planId
            ? state.planApproval
            : null,
        items: state.items.map((item) => {
          if (!isPendingRequest(item) || pending.has(item.id)) {
            return item;
          }
          return item.kind === "askUser"
            ? { ...item, status: "closed" }
            : { ...item, responded: true, response: null };
        }),
      };
    }

    case "request_expired":
      if (msg.data.kind === "ask" && state.projectTrust?.id === msg.data.id) {
        return { ...state, projectTrust: null };
      }
      return {
        ...state,
        items: state.items.map((item) => {
          if (
            msg.data.kind === "permission" &&
            item.kind === "permission" &&
            item.id === msg.data.id
          ) {
            return {
              ...item,
              responded: true,
              response: msg.data.response ?? "deny",
            };
          }
          if (
            msg.data.kind === "ask" &&
            item.kind === "askUser" &&
            item.id === msg.data.id
          ) {
            return {
              ...item,
              status: msg.data.answered ? "answered" : "closed",
              selection: msg.data.selection,
            };
          }
          return item;
        }),
      };

    case "turn_complete":
      return state;

    case "loop_complete": {
      let next = finalizeAssistant(state);
      next = finalizeCurrentThinking(next);
      return {
        ...next,
        items: [
          ...next.items,
          { kind: "done", id: nextId("done"), elapsed: msg.data.elapsed },
        ],
      };
    }

    case "usage":
      return { ...state, usage: msg.data };

    case "error": {
      // Mirror loop_complete: the run is over, so close the streaming
      // assistant/thinking items instead of leaving the cursor
      // blinking and currentAssistantId appending future text into them.
      let next = finalizeAssistant(state);
      next = finalizeCurrentThinking(next);
      return {
        ...next,
        items: [
          ...next.items,
          { kind: "error", id: nextId("err"), content: msg.data.message },
        ],
      };
    }

    case "compact":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "system",
            id: nextId("sys"),
            content: `⟳ ${msg.data.message}`,
          },
        ],
      };

    case "retry":
      return {
        ...state,
        items: [
          ...state.items,
          {
            kind: "system",
            id: nextId("sys"),
            content: `↻ Retrying: ${msg.data.reason}`,
          },
        ],
      };

    case "pong":
      return state;

    case "history":
      return { ...state, history: msg.data.entries };

    case "todo_update":
      return {
        ...state,
        todos:
          msg.data.tasks.length === 0
            ? null
            : { boardId: msg.data.boardId, tasks: msg.data.tasks },
      };

    case "subagents":
      return { ...state, subagents: msg.data.list };

    case "background_tasks":
      return { ...state, backgroundTasks: msg.data.list };

    case "teammates":
      return { ...state, teammates: msg.data.list };

    case "followups":
      return { ...state, followUps: msg.data.list };

    case "model_list":
      return { ...state, modelPicker: msg.data };

    case "provider_list":
      return { ...state, providerPicker: msg.data };

    case "rewind_list":
      return { ...state, rewindPicker: msg.data.snapshots };

    case "thinking_form":
      return { ...state, thinkingPicker: msg.data };

    case "file_complete_response":
      return { ...state, fileMatches: msg.data };

    case "image_saved":
      return {
        ...state,
        imageResults: [
          ...state.imageResults,
          { clientId: msg.data.clientId, path: msg.data.path },
        ],
      };

    case "image_error":
      return {
        ...state,
        imageResults: [
          ...state.imageResults,
          { clientId: msg.data.clientId, message: msg.data.message },
        ],
      };

    case "tool_output": {
      const { toolId, output } = msg.data;
      let items: ChatItem[] | undefined;
      for (let index = 0; index < state.items.length; index++) {
        const item = state.items[index];
        if (
          item.kind === "tool" &&
          item.toolId === toolId &&
          item.status === "running" &&
          item.output !== output
        ) {
          items ??= state.items.slice();
          items[index] = { ...item, output };
        }
      }
      return items ? { ...state, items } : state;
    }

    default:
      return assertNever(msg);
  }
}

export function chatReducer(state: ChatState, action: Action): ChatState {
  switch (action.kind) {
    case "connection":
      return {
        ...state,
        connection: action.status,
        // A close and a new open can land in the same React render.
        connectionRevision:
          state.connectionRevision + (action.status === "connected" ? 1 : 0),
      };

    case "message": {
      const next = applyMessage(state, action.message);
      return next.items.length > state.items.length ||
        action.message.type === "interaction_snapshot" ||
        action.message.type === "request_expired"
        ? trimChatItems(next)
        : next;
    }

    case "closePlanApproval":
      return { ...state, planApproval: null };

    case "closeTree":
      return { ...state, tree: null, treeSummary: undefined };
    case "closeSessions":
      return { ...state, sessions: null };

    case "closeModelPicker":
      return { ...state, modelPicker: null };

    case "closeProviderPicker":
      return { ...state, providerPicker: null };

    case "closeRewindPicker":
      return { ...state, rewindPicker: null };

    case "closeThinkingPicker":
      return { ...state, thinkingPicker: null };

    case "openThinkingPicker":
      return {
        ...state,
        thinkingPicker: {
          current: state.thinkingLevel,
          levels: state.thinkingLevels,
        },
      };

    case "appendHistory": {
      const text = withoutInternalBlocks(action.text).trim();
      if (!text) {
        return state;
      }
      const history =
        state.history[state.history.length - 1] === text
          ? state.history
          : [...state.history, text];
      return { ...state, history };
    }

    case "consumeImageResult":
      return {
        ...state,
        imageResults: state.imageResults.filter(
          (entry) => entry.clientId !== action.clientId,
        ),
      };

    default:
      return assertNever(action);
  }
}

export interface ChatApi {
  state: ChatState;
  dispatchMessage: (message: ServerMessage) => void;
  setConnection: (status: ConnectionStatus) => void;
  closePlanApproval: () => void;
  closeSessions: () => void;
  closeTree: () => void;
  closeModelPicker: () => void;
  closeProviderPicker: () => void;
  closeRewindPicker: () => void;
  closeThinkingPicker: () => void;
  openThinkingPicker: () => void;
  appendHistory: (text: string) => void;
  consumeImageResult: (clientId: string) => void;
}

export function useChat(): ChatApi {
  const [state, dispatch] = useReducer(chatReducer, initialState);

  const dispatchMessage = useCallback((message: ServerMessage) => {
    dispatch({ kind: "message", message });
  }, []);

  const setConnection = useCallback((status: ConnectionStatus) => {
    dispatch({ kind: "connection", status });
  }, []);

  const closePlanApproval = useCallback(() => {
    dispatch({ kind: "closePlanApproval" });
  }, []);

  const closeTree = useCallback(() => {
    dispatch({ kind: "closeTree" });
  }, []);

  const closeSessions = useCallback(() => {
    dispatch({ kind: "closeSessions" });
  }, []);

  const closeModelPicker = useCallback(() => {
    dispatch({ kind: "closeModelPicker" });
  }, []);

  const closeProviderPicker = useCallback(() => {
    dispatch({ kind: "closeProviderPicker" });
  }, []);

  const closeRewindPicker = useCallback(() => {
    dispatch({ kind: "closeRewindPicker" });
  }, []);

  const closeThinkingPicker = useCallback(() => {
    dispatch({ kind: "closeThinkingPicker" });
  }, []);

  const openThinkingPicker = useCallback(() => {
    dispatch({ kind: "openThinkingPicker" });
  }, []);

  const appendHistory = useCallback((text: string) => {
    dispatch({ kind: "appendHistory", text });
  }, []);

  const consumeImageResult = useCallback((clientId: string) => {
    dispatch({ kind: "consumeImageResult", clientId });
  }, []);

  return {
    state,
    dispatchMessage,
    setConnection,
    closePlanApproval,
    closeSessions,
    closeTree,
    closeModelPicker,
    closeProviderPicker,
    closeRewindPicker,
    closeThinkingPicker,
    openThinkingPicker,
    appendHistory,
    consumeImageResult,
  };
}
