import { McpAppRequests, type RequestApp } from "#/lib/mcp-app-requests";
import { workspaceRequests } from "./workspace";
import { incomingMessages } from "#/hooks/incoming";
import type { ConnectionStatus } from "#/types";
import {
  isServerMessage,
  displayMessage,
  hasMessageText,
  PING_INTERVAL_MS,
  RECONNECT_DELAY_MS,
  type ClientMessage,
  type ServerMessage,
} from "./chat";
import type { Endpoint } from "./endpoint";

export function connectRemote(
  endpoint: Endpoint,
  dispatch: (message: ServerMessage) => void,
  status: (value: ConnectionStatus) => void,
) {
  let current: WebSocket | undefined;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let heartbeat: ReturnType<typeof setInterval> | undefined;
  let probe: AbortController | undefined;
  let delay = RECONNECT_DELAY_MS;
  const apps = new McpAppRequests();
  const files = workspaceRequests(send);
  const requestApp: RequestApp = (appId, operation) =>
    apps.request(appId, operation, (msg) => (send(msg) ? "sent" : "dropped"));
  const incoming = incomingMessages((message) => {
    if (message.type === "replay_user" || message.type === "replay_assistant") {
      const content = displayMessage(message.data.content);
      if (content) dispatch({ ...message, data: { content } });
      return;
    }
    if (
      message.type === "steering_delivered" ||
      message.type === "steering_queued"
    ) {
      const text = displayMessage(message.data.text);
      if (text) dispatch({ ...message, data: { text } });
      return;
    }
    if (message.type === "system") {
      const text = displayMessage(message.data.message);
      if (text)
        dispatch({ ...message, data: { ...message.data, message: text } });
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
    if (message.type === "workspace_response") files.receive(message.data);
    else if (!apps.receive(message)) dispatch(message);
  });
  function disconnect() {
    apps.close();
    files.close();
    probe?.abort();
    clearTimeout(retry);
    clearInterval(heartbeat);
    const previous = current;
    current = undefined;
    previous?.close();
  }
  function open() {
    disconnect();
    const ws = new WebSocket(endpoint.socket);
    current = ws;
    retry = setTimeout(lost, 10000);
    function lost() {
      if (current !== ws) return;
      disconnect();
      incoming.flush();
      status("reconnecting");
      const controller = new AbortController();
      probe = controller;
      void fetch(endpoint.auth, {
        signal: controller.signal,
        redirect: "error",
      })
        .then((response) => {
          if (!controller.signal.aborted && response.status === 401) {
            disconnect();
            status("unauthorized");
          }
        })
        .catch(() => undefined);
      retry = setTimeout(open, delay);
      delay = Math.min(delay * 1.5, 30000);
    }
    let lastSeen = Date.now();
    ws.onopen = () => {
      if (current !== ws) return;
      delay = RECONNECT_DELAY_MS;
      clearTimeout(retry);
      status("connected");
      heartbeat = setInterval(() => {
        if (Date.now() - lastSeen > 4 * PING_INTERVAL_MS) lost();
        else send({ type: "ping", data: {} });
      }, PING_INTERVAL_MS);
    };
    ws.onclose = lost;
    ws.onerror = lost;
    ws.onmessage = ({ data }) => {
      if (current !== ws || typeof data !== "string") return;
      let msg: unknown;
      try {
        msg = JSON.parse(data);
      } catch {
        return;
      }
      if (isServerMessage(msg)) {
        lastSeen = Date.now();
        incoming.receive(msg);
      }
    };
  }
  function send(message: ClientMessage) {
    if (
      message.type === "user_message" &&
      !hasMessageText(message.data.content)
    )
      return false;
    if (current?.readyState !== WebSocket.OPEN) return false;
    try {
      current.send(JSON.stringify(message));
      return true;
    } catch {
      return false;
    }
  }
  open();
  return {
    send,
    requestApp,
    requestFile: files.request,
    close() {
      disconnect();
      incoming.discard();
    },
  };
}
