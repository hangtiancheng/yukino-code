import type { AgentControl } from "@shared/agent-types";
import type { ApplicationAction } from "@shared/application-actions";
import type {
  BridgeEvent,
  CommandSummary,
  DraftAttachment,
  InitState,
  ModelListResult,
  McpAppOperation,
  MessageDelivery,
  PermissionResponse,
  ProviderInput,
  ResumeResult,
  SessionSummary,
  SettingsSnapshot,
  TerminalEvent,
  WindowMode,
  WindowUnloadAction,
  YukinoApi,
} from "@shared/ipc-types";
import { monitorArgument } from "@shared/monitor";
import type {
  FileEntry,
  FileSnapshot,
  WorkspaceSnapshot,
  RuntimeOverview,
  RuntimeSnapshot,
  RuntimeAction,
} from "@shared/workspace-types";
import { contextBridge, ipcRenderer } from "electron";

import { listenForMonitor, monitorApi, workspaceMonitorApi } from "./monitor";

const isMonitor = process.argv.includes(monitorArgument);
listenForMonitor(isMonitor);
const ready = isMonitor ? undefined : ipcRenderer.invoke("yukino:ready");
void ready?.catch(() => undefined);

const invoke = async <T>(channel: string, ...args: unknown[]): Promise<T> => {
  await ready;
  return ipcRenderer.invoke(channel, ...args) as Promise<T>;
};

/**
 * Typed facade over the main-process yukino bridge. Exposed as `window.electronApi`.
 * Every method is a thin wrapper around an ipcRenderer.invoke/on call so the
 * renderer never touches Node or Electron internals directly.
 */
const electronApi = {
  ...workspaceMonitorApi,
  openApplicationMenu: (x, y) => {
    ipcRenderer.send("application:menu", x, y);
  },
  setApplicationActionAvailability: (availability) => {
    ipcRenderer.send("application:availability", availability);
  },
  onApplicationAction: (callback) => {
    const listener = (_: unknown, action: ApplicationAction): void => {
      callback(action);
    };
    ipcRenderer.on("application:action", listener);
    return () => ipcRenderer.removeListener("application:action", listener);
  },
  controlWindow: (action): void => {
    ipcRenderer.send("window:control", action);
  },
  onWindowMode: (callback): (() => void) => {
    const listener = (_: unknown, mode: WindowMode): void => {
      callback(mode);
    };
    ipcRenderer.on("window:mode", listener);
    ipcRenderer.send("window:control", "get-mode");
    return () => ipcRenderer.removeListener("window:mode", listener);
  },
  onWindowUnloadRequest: (callback) => {
    const listener = (_: unknown, action: WindowUnloadAction): void => {
      callback(action);
    };
    ipcRenderer.on("window:unload-request", listener);
    return () => ipcRenderer.removeListener("window:unload-request", listener);
  },
  respondToWindowUnload: (action, confirmed) => {
    ipcRenderer.send("window:unload-response", action, confirmed);
  },
  getAgentState: () => invoke("yukino:agent-state"),
  controlAgent: (action: AgentControl) =>
    invoke("yukino:agent-control", action),
  setPreferences: (patch, persist) =>
    invoke("yukino:set-preferences", patch, persist),
  reloadResources: () => invoke("yukino:reload"),
  transferSession: (action, options) =>
    invoke("yukino:transfer", action, options),
  runtimeAction: (action: RuntimeAction): Promise<void> =>
    invoke("yukino:runtime-action", action),
  saveProvider: (input: ProviderInput): Promise<void> =>
    invoke("yukino:save-provider", input),
  requestMcpApp: (
    appId: string,
    operation: McpAppOperation,
  ): Promise<unknown> => invoke("yukino:mcp-app", appId, operation),
  respondPlan: (
    id: string,
    choice: "approve" | "feedback",
    feedback?: string,
  ): Promise<void> => invoke("yukino:respond-plan", id, choice, feedback),
  workspaceInfo: () => invoke("workspace:info"),
  workspaceSelectFiles: (cwd) => invoke("workspace:select-files", cwd),
  workspaceList: (path?: string): Promise<FileEntry[]> =>
    invoke("workspace:list", path),
  workspaceRead: (cwd, path): Promise<FileSnapshot> =>
    invoke("workspace:read", cwd, path),
  workspaceSave: (cwd, path, content, revision): Promise<FileSnapshot> =>
    invoke("workspace:save", cwd, path, content, revision),
  terminalOpen: (id, cwd, size) => invoke("terminal:open", id, cwd, size),
  terminalInput: (id, data) => {
    ipcRenderer.send("terminal:input", id, data);
  },
  terminalResize: (id, size) => {
    ipcRenderer.send("terminal:resize", id, size);
  },
  terminalAck: (id) => {
    ipcRenderer.send("terminal:ack", id);
  },
  terminalClose: (id) => {
    ipcRenderer.send("terminal:close", id);
  },
  onTerminalEvent: (callback) => {
    const listener = (_: unknown, id: string, event: TerminalEvent): void => {
      callback(id, event);
    };
    ipcRenderer.on("terminal:event", listener);
    return () => ipcRenderer.removeListener("terminal:event", listener);
  },
  workspaceSnapshot: (): Promise<WorkspaceSnapshot> =>
    invoke("workspace:snapshot"),
  getRuntime: (): Promise<RuntimeSnapshot> => invoke("yukino:runtime"),
  getRuntimeOverview: (): Promise<RuntimeOverview> =>
    invoke("yukino:runtime-overview"),
  setPermissionMode: (
    mode: "default" | "acceptEdits" | "plan" | "bypassPermissions",
  ): Promise<void> => invoke("yukino:permission-mode", mode),
  rewind: (
    id: string,
    mode: "code_only" | "conversation_only" | "code_and_conversation",
  ): Promise<void> => invoke("yukino:rewind", id, mode),
  openConfig: (): Promise<void> => invoke("yukino:open-config"),
  openLogs: (): Promise<void> => invoke("yukino:open-logs"),
  selectAttachments: (): Promise<DraftAttachment[]> =>
    invoke("yukino:attachments"),
  pasteImage: (): Promise<DraftAttachment> => invoke("yukino:paste-image"),
  init: (): Promise<InitState> => invoke("yukino:init"),
  send: (
    text: string,
    delivery?: MessageDelivery,
    inputId?: string,
  ): Promise<void> => invoke("yukino:send", text, delivery, inputId),
  cancelQueuedMessage: (id: string): Promise<string> =>
    invoke("yukino:cancel-queued-message", id),
  abort: (): Promise<void> => invoke("yukino:abort"),
  newSession: (): Promise<{ sessionId: string }> =>
    invoke("yukino:new-session"),
  listSessions: (): Promise<SessionSummary[]> => invoke("yukino:list-sessions"),
  resumeSession: (sessionId: string, cwd?: string): Promise<ResumeResult> =>
    invoke("yukino:resume-session", sessionId, cwd),
  selectFolder: (): Promise<{ cwd: string | null }> =>
    invoke("yukino:select-folder"),
  respondPermission: (
    id: string,
    response: PermissionResponse,
  ): Promise<void> => invoke("yukino:respond-permission", id, response),
  respondAsk: (id: string, answers: Record<string, string>): Promise<void> =>
    invoke("yukino:respond-ask", id, answers),
  getTheme: (): Promise<{
    mode: "system" | "light" | "dark";
    dark: boolean;
  }> => invoke("yukino:get-theme"),
  setTheme: (mode: "system" | "light" | "dark"): Promise<void> =>
    invoke("yukino:set-theme", mode),
  listCommands: (): Promise<CommandSummary[]> => invoke("yukino:list-commands"),
  runCommand: (input: string): Promise<void> =>
    invoke("yukino:run-command", input),
  getSettings: (): Promise<SettingsSnapshot> => invoke("yukino:get-settings"),
  listModels: (): Promise<ModelListResult> => invoke("yukino:list-models"),
  setProvider: (index: number): Promise<void> =>
    invoke("yukino:set-provider", index),
  setModel: (model: string): Promise<void> => invoke("yukino:set-model", model),
  setThinkingLevel: (level: string): Promise<void> =>
    invoke("yukino:set-thinking-level", level),

  /** Subscribe to the agent event stream. Returns an unsubscribe function. */
  onEvent: (callback: (event: BridgeEvent) => void): (() => void) => {
    const listener = (_: unknown, event: BridgeEvent): void => {
      callback(event);
    };
    ipcRenderer.on("yukino:event", listener);
    return () => ipcRenderer.removeListener("yukino:event", listener);
  },

  /** Subscribe to native theme changes. Returns an unsubscribe function. */
  onTheme: (callback: (theme: "dark" | "light") => void): (() => void) => {
    const listener = (_: unknown, theme: "dark" | "light"): void => {
      callback(theme);
    };
    ipcRenderer.on("yukino:theme", listener);
    return () => ipcRenderer.removeListener("yukino:theme", listener);
  },
} satisfies YukinoApi;

if (isMonitor) {
  contextBridge.exposeInMainWorld("monitorApi", monitorApi);
} else {
  contextBridge.exposeInMainWorld("electronApi", electronApi);
}
