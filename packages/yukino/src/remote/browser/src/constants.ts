import type {
  ClientMessage,
  PermissionResponse,
  ProviderSavePayload,
  RewindChoice,
  ToolItem,
} from "#/types.js";

export const MCP_APP_DEFAULT_HEIGHT = 480;
export const MCP_APP_MIN_HEIGHT = 100;
export const MCP_APP_MAX_HEIGHT = 1200;
export const MCP_APP_REQUEST_TIMEOUT_MS = 10 * 60 * 1000;
export const MCP_APP_INITIALIZE_TIMEOUT_MS = 20_000;
export const MCP_APP_LOADING = "Loading app…";
export const MCP_APP_DISCONNECTED =
  "The app is disconnected. Reconnect and try again.";
export const MCP_APP_REQUEST_TIMEOUT = "The app request timed out. Try again.";
export const MCP_APP_INITIALIZE_TIMEOUT =
  "The app did not connect. Retry to load it again.";
export const MCP_APP_HOST_INFO = { name: "Yukino Remote", version: "1.0.0" };
export const MCP_APP_TEARDOWN_TIMEOUT_MS = 500;
export const MCP_APP_RESOURCE_MISSING =
  "The MCP server did not return an app HTML resource.";
export const MCP_APP_FRAME_MISSING = "The app frame is unavailable.";
export const MCP_APP_MESSAGE_FAILED =
  "The message could not be sent. Reconnect and try again.";
export const MCP_APP_LINK_BLOCKED = "Only HTTP and HTTPS links can be opened.";
export const MCP_APP_RETRY = "Retry";

export const PROTOCOLS: ProviderSavePayload["protocol"][] = [
  "anthropic",
  "openai",
  "openai-compat",
];

export const RESPONSE_OPTIONS: {
  value: PermissionResponse;
  label: string;
  className: string;
}[] = [
  {
    value: "allow",
    label: "Allow once",
    className: "bg-accent text-accent-contrast hover:bg-accent-hover",
  },
  {
    value: "allowAlways",
    label: "Remember for this project",
    className: "border border-accent/40 text-accent hover:bg-accent-bg",
  },
  {
    value: "deny",
    label: "Deny",
    className: "border border-error/30 text-error hover:bg-error-bg",
  },
];

export const RESPONSE_LABEL: Record<string, string> = {
  allow: "Allowed once",
  allowAlways: "Allowed for all project agents",
  deny: "Denied",
};

export const RESTORE_OPTIONS: { action: RewindChoice; label: string }[] = [
  { action: "code_and_conversation", label: "Restore code and conversation" },
  { action: "conversation_only", label: "Restore conversation only" },
  { action: "code_only", label: "Restore code only" },
];

export const STATUS_META: Record<
  ToolItem["status"],
  { label: string; pill: string; panel: string }
> = {
  running: {
    label: "running…",
    pill: "bg-accent-bg text-accent",
    panel: "border-accent/30 bg-tool-pending",
  },
  ok: {
    label: "✓",
    pill: "bg-success-bg text-success",
    panel: "border-border/75 bg-tool-success",
  },
  err: {
    label: "✗",
    pill: "bg-error-bg text-error",
    panel: "border-error/30 bg-tool-error",
  },
};

export const STATUS_PILL: Record<string, string> = {
  running: "bg-accent-bg text-accent",
  completed: "bg-success-bg text-success",
  failed: "bg-error-bg text-error",
  stopped: "bg-warning-bg text-warning",
  cancelled: "bg-warning-bg text-warning",
  idle: "bg-surface text-muted",
};

export const FILE_COMPLETE_DEBOUNCE_MS = 150;

export const MAX_PENDING_MESSAGES = 100;
export const MAX_PENDING_BYTES = 1_000_000;

export const PING_INTERVAL_MS = 10_000;
// Only a user's chat body is worth replaying after a reconnect. Approvals
// (permission/ask/plan), pings and transient UI actions are stale by the time
// the socket returns — replaying them could re-authorize or re-trigger an old
// request — so they are dropped offline. Image uploads are large and resolve via
// a server reply. The composer owns their retries.
export const QUEUEABLE_OFFLINE = new Set<ClientMessage["type"]>([
  "user_message",
]);
export const RECONNECT_DELAY_MS = 3_000;
export const ACCESS_TOKEN_KEY = "yukino.remote.accessToken";

export const MAX_CHAT_ITEMS = 1000;

export const STORAGE_KEY = "yukino-theme";

export const REMOTE_AUTH_REQUIRED =
  "Open or paste the full invitation URL from yukino --remote, including #token=.";

export const REMOTE_AUTH_STATUS = "Invitation required";
export const REMOTE_INVITE_INVALID =
  "Paste an invitation URL for this server with a #token= fragment.";
export const REMOTE_INVITE_REJECTED =
  "The server rejected this invitation. Use the latest link from the terminal.";

export const IMAGE_UPLOAD_TIMEOUT_MS = 45_000;
export const IMAGE_UPLOAD_ERRORS = {
  expired: REMOTE_INVITE_REJECTED,
  failed: "Image upload failed.",
  tooLarge: "Image exceeds the upload limit.",
  timeout: "Upload timed out. Try again.",
  readFailed: "Could not read the image file.",
};
