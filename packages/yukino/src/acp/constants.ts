import type { ToolKind } from "@agentclientprotocol/sdk";

export const ACP_AGENT_INFO = { name: "yukino", title: "Yukino" };
export const ACP_SESSION_PAGE_SIZE = 50;
export const ACP_MODEL_CONFIG_ID = "model";
export const ACP_SESSION_BUSY = "The session is already processing a request.";
export const ACP_DISK_RESTORE_DISABLED =
  "Saved sessions cannot be restored with --no-persist.";
export const ACP_MEMORY_MCP_CHANGE =
  "The MCP servers of an in-memory session cannot be changed during restoration.";
export const ACP_WEBSOCKET_PATH = "/acp";
export const ACP_WEBSOCKET_PORT = 18889;
export const ACP_WEBSOCKET_DEFAULT_ADDRESS = `127.0.0.1:${String(ACP_WEBSOCKET_PORT)}`;
export const ACP_WEBSOCKET_LOOPBACK_REQUIRED =
  "ACP WebSocket must listen on a loopback address.";
export const ACP_WEBSOCKET_NOT_BOUND =
  "ACP WebSocket server did not bind to a TCP address.";

export const ACP_TOOL_KINDS: ReadonlyMap<string, ToolKind> = new Map([
  ["ReadFile", "read"],
  ["WriteFile", "edit"],
  ["EditFile", "edit"],
  ["Glob", "search"],
  ["Grep", "search"],
  ["ToolSearch", "search"],
  ["Bash", "execute"],
  ["PowerShell", "execute"],
  ["CodeMode", "execute"],
  ["ComputerUse", "execute"],
  ["Agent", "think"],
  ["TaskStop", "think"],
  ["TaskOutput", "think"],
  ["TodoWrite", "think"],
  ["EnterPlanMode", "switch_mode"],
  ["ExitPlanMode", "switch_mode"],
  ["WebFetch", "fetch"],
]);
