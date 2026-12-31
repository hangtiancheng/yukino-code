import type {
  AgentControl,
  AgentPreferences,
  AgentState,
} from "@shared/agent-types";
import type {
  ApplicationAction,
  ApplicationActionAvailability,
} from "@shared/application-actions";
import type { ErrorKey } from "@shared/i18n";
import type { MonitorSnapshot } from "@shared/monitor";
import type {
  FileEntry,
  FileSnapshot,
  WorkspaceSnapshot,
  RuntimeOverview,
  RuntimeSnapshot,
  WorkbenchPage,
  RuntimeAction,
  WorkspaceInfo,
} from "@shared/workspace-types";
import type { PreferencesPatch } from "@yukino.js/yukino/config";
import type { UserBashResult } from "@yukino.js/yukino/conversation";
import type { McpApp } from "@yukino.js/yukino/mcp";
import type { ToolResultContentBlock, Question } from "@yukino.js/yukino/tools";

// Shared, IPC-serializable contract between the main process (yukino bridge)
// and the renderer. Everything crossing the contextBridge must be plain JSON —
// no Error objects, no class instances, no functions.

export type { McpApp } from "@yukino.js/yukino/mcp";
export type ToolContentBlock = ToolResultContentBlock;
export type McpAppOperation =
  | { method: "read_resource"; params: { uri: string } }
  | {
      method: "call_tool";
      params: { name: string; arguments?: Record<string, unknown> };
    };

export interface DraftAttachment {
  path: string;
  preview?: string;
}

export type PermissionResponse = "allow" | "deny" | "allowAlways";
export type MessageDelivery = "steer" | "followUp";

export interface PermissionRequestPayload {
  id: string;
  toolCallId: string;
  toolName: string;
  args: Record<string, unknown>;
  /** Human-readable reason the permission system attached to this request. */
  reason: string;
  rememberPatterns?: string[];
  /** Subagent origin, when the request came from a spawned agent. */
  source?: { agentName: string; cwd: string };
}

export interface AskRequestPayload {
  purpose: "question" | "project_trust";
  id: string;
  questions: Question[];
}

export interface UsagePayload {
  inputTokens: number;
  outputTokens: number;
  cacheReadInputTokens?: number;
  cacheCreationInputTokens?: number;
}

export interface SessionSummary {
  id: string;
  firstMessage: string;
  archived: boolean;
  tags: string[];
  messageCount: number;
  modTime: number;
  /** Canonical project directory this session belongs to. */
  cwd: string;
  /** sha256(canonicalPath(cwd)) — stable per-project grouping key. */
  projectKey: string;
  /** Epoch ms of the last real user message; null when the session has none.
   *  This is the ordering key so merely viewing a session never reorders it. */
  lastUserMessageTime: number | null;
}

/** Flattened transcript message sent to the renderer on session resume. */
export interface HistoryMessage {
  role: string;
  /** Plain text, or the text projection of content blocks. */
  content: string;
  timestamp: number;
  toolUses?: {
    toolUseId: string;
    toolName: string;
    arguments: Record<string, unknown>;
  }[];
  toolResults?: {
    toolUseId: string;
    content: string;
    contentBlocks?: ToolContentBlock[];
    isError: boolean;
  }[];
  thinking?: string;
  userBash?: UserBashResult;
}

export type InitState =
  | {
      ok: true;
      cwd: string;
      /** sha256(canonicalPath(cwd)) — matches SessionSummary.projectKey. */
      projectKey: string;
      providerName: string;
      model: string;
      sessionId: string;
      permissionMode: string;
      contextWindow: number;
      thinkingLevel: string;
    }
  | {
      ok: false;
      error: string;
      errorKey?: ErrorKey;
      cwd?: string;
      kind?: "project" | "config" | "runtime";
      details?: string;
      /** Path of the config file the user needs to create/edit. */
      configPath?: string;
    };

/** Subagent lifecycle activity (mirrors RuntimeSubagentEvent). */
type SubagentActivity = {
  toolCallId: string;
  role: string;
  background: boolean;
} & (
  | { type: "started" }
  | { type: "tool_use"; toolId: string; toolName: string }
  | { type: "tool_result"; toolId: string }
  | { type: "turn_complete" }
  | { type: "finished"; status: "completed" | "failed" | "stopped" }
);

/**
 * The full stream of events pushed from main to renderer on the
 * `yukino:event` channel.
 */
export type BridgeEvent =
  | { type: "preferences"; data: AgentPreferences }
  | { type: "queue_changed"; data: AgentState["queue"] }
  | { type: "user_input"; data: { id: string; text: string } }
  | { type: "runtime_changed" }
  | { type: "sessions_changed" }
  | { type: "tool_output"; data: { toolId: string; output: string } }
  | { type: "workspace_changed"; data: { cwd: string; paths: string[] | null } }
  | {
      type: "plan_approval";
      data: { id: string; content: string; path: string } | null;
    }
  | { type: "open_settings" }
  | { type: "open_runtime"; page?: WorkbenchPage }
  | { type: "init_state"; data: InitState }
  | { type: "run_state"; data: { streaming: boolean } }
  | { type: "stream_text"; data: { text: string } }
  | { type: "thinking_text"; data: { text: string } }
  | {
      type: "tool_use";
      data: {
        toolId: string;
        toolName: string;
        args: Record<string, unknown>;
        workspacePath?: string;
      };
    }
  | {
      type: "tool_result";
      data: {
        toolId: string;
        toolName: string;
        output: string;
        mcpApp?: McpApp;
        contentBlocks?: ToolContentBlock[];
        isError: boolean;
        elapsed: number;
      };
    }
  | { type: "turn_complete" }
  | { type: "loop_complete"; data: { stopReason: string } }
  | { type: "usage"; data: UsagePayload }
  | { type: "error"; data: { message: string } }
  | { type: "system"; data: { message: string; markdown?: boolean } }
  | { type: "compact"; data: { message: string } }
  | { type: "retry"; data: { reason: string; delay: number } }
  | { type: "permission_request"; data: PermissionRequestPayload }
  | {
      type: "permission_resolved";
      data: { id: string; response: PermissionResponse };
    }
  | { type: "ask_request"; data: AskRequestPayload }
  | { type: "ask_resolved"; data: { id: string } }
  | { type: "subagent"; data: SubagentActivity }
  | { type: "session_changed"; data: { sessionId: string; cwd: string } }
  /** Pushed after a bridge-side session resume (e.g. the /resume command). */
  | { type: "history"; data: HistorySnapshot };

export interface HistorySnapshot {
  sessionId: string;
  messages: HistoryMessage[];
}

export interface ResumeResult {
  sessionId: string;
  cwd: string;
  switchedCwd: boolean;
}

/** A slash command surfaced in the composer's command panel. */
export interface CommandSummary {
  isSkill: boolean;
  name: string;
  description: string;
  type: "local" | "local_ui" | "prompt" | "skill_fork";
}

/** A provider entry as shown in the settings picker. */
export interface ProviderInput {
  name: string;
  protocol: "anthropic" | "openai" | "openai-compat";
  base_url: string;
  api_key: string;
  model: string;
}

interface ProviderSummary {
  name: string;
  protocol: string;
  baseUrl: string;
  model: string;
}

/** Snapshot of everything the settings page needs. */
export interface SettingsSnapshot {
  preferences: AgentPreferences;
  providers: ProviderSummary[];
  /** Index into `providers` of the active provider. */
  currentProvider: number;
  model: string;
  thinkingLevel: string;
  thinkingLevels: string[];
}

export interface ModelListResult {
  status: "loading" | "ready" | "empty" | "error";
  models: { id: string; name: string | null }[];
  current: string;
}

export type WindowMode = "normal" | "maximized" | "fullscreen";
type WindowAction = "minimize" | "toggle-maximize" | "close";
export type WindowUnloadAction = "close" | "quit" | "reload";

export interface TerminalSize {
  cols: number;
  rows: number;
}

export type TerminalEvent =
  | { type: "ready"; mode: "pty" | "line" }
  | { type: "output"; text: string }
  | { type: "error"; message: string }
  | { type: "exit"; code: number | null; signal: string | null };

/** The API surface exposed to the renderer as `window.electronApi`. */
export interface YukinoApi {
  openMonitor(): void;
  publishMonitor(snapshot: MonitorSnapshot): void;
  onMonitorStop(callback: () => void): () => void;
  setApplicationActionAvailability(
    availability: ApplicationActionAvailability,
  ): void;
  onApplicationAction(
    callback: (action: ApplicationAction) => void,
  ): () => void;
  controlWindow(action: WindowAction): void;
  onWindowMode(callback: (mode: WindowMode) => void): () => void;
  onWindowUnloadRequest(
    callback: (action: WindowUnloadAction) => void,
  ): () => void;
  respondToWindowUnload(action: WindowUnloadAction, confirmed: boolean): void;
  getAgentState(): Promise<AgentState>;
  controlAgent(action: AgentControl): Promise<unknown>;
  setPreferences(
    patch: PreferencesPatch,
    persist: boolean,
  ): Promise<SettingsSnapshot>;
  reloadResources(): Promise<void>;
  transferSession(
    action: "import" | "export" | "diagnostics",
    options?: {
      format: "jsonl" | "html";
      scope: "active" | "tree";
      redact: boolean;
    },
  ): Promise<boolean>;
  runtimeAction(action: RuntimeAction): Promise<void>;
  workspaceInfo(): Promise<WorkspaceInfo>;
  workspaceSelectFiles(cwd: string): Promise<string[]>;
  workspaceList(path?: string): Promise<FileEntry[]>;
  workspaceRead(cwd: string, path: string): Promise<FileSnapshot>;
  workspaceSave(
    cwd: string,
    path: string,
    content: string,
    revision: string,
  ): Promise<FileSnapshot>;
  terminalOpen(id: string, cwd: string, size: TerminalSize): Promise<void>;
  terminalInput(id: string, data: string): void;
  terminalResize(id: string, size: TerminalSize): void;
  terminalAck(id: string): void;
  terminalClose(id: string): void;
  onTerminalEvent(
    callback: (id: string, event: TerminalEvent) => void,
  ): () => void;
  workspaceSnapshot(): Promise<WorkspaceSnapshot>;
  getRuntime(): Promise<RuntimeSnapshot>;
  getRuntimeOverview(): Promise<RuntimeOverview>;
  setPermissionMode(
    mode: "default" | "acceptEdits" | "plan" | "bypassPermissions",
  ): Promise<void>;
  rewind(
    id: string,
    mode: "code_only" | "conversation_only" | "code_and_conversation",
  ): Promise<void>;
  respondPlan(
    id: string,
    choice: "approve" | "feedback",
    feedback?: string,
  ): Promise<void>;
  requestMcpApp(appId: string, operation: McpAppOperation): Promise<unknown>;
  openConfig(): Promise<void>;
  openLogs(): Promise<void>;
  selectAttachments(): Promise<DraftAttachment[]>;
  pasteImage(): Promise<DraftAttachment>;
  init(): Promise<InitState>;
  send(
    text: string,
    delivery?: MessageDelivery,
    inputId?: string,
  ): Promise<void>;
  cancelQueuedMessage(id: string): Promise<string>;
  abort(): Promise<void>;
  newSession(): Promise<{ sessionId: string }>;
  listSessions(): Promise<SessionSummary[]>;
  resumeSession(sessionId: string, cwd?: string): Promise<ResumeResult>;
  selectFolder(): Promise<{ cwd: string | null }>;
  respondPermission(id: string, response: PermissionResponse): Promise<void>;
  respondAsk(id: string, answers: Record<string, string>): Promise<void>;
  getTheme(): Promise<{ mode: "system" | "light" | "dark"; dark: boolean }>;
  setTheme(mode: "system" | "light" | "dark"): Promise<void>;
  /** Slash commands for the composer's command panel. */
  listCommands(): Promise<CommandSummary[]>;
  /** Runs a slash command; results stream back as BridgeEvents. */
  runCommand(input: string): Promise<void>;
  /** Settings snapshot: providers, current provider/model, thinking levels. */
  saveProvider(input: ProviderInput): Promise<void>;
  getSettings(): Promise<SettingsSnapshot>;
  listModels(): Promise<ModelListResult>;
  setProvider(index: number): Promise<void>;
  setModel(model: string): Promise<void>;
  setThinkingLevel(level: string): Promise<void>;
  onEvent(callback: (event: BridgeEvent) => void): () => void;
  onTheme(callback: (theme: "dark" | "light") => void): () => void;
}
