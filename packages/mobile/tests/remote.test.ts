import { afterEach, describe, expect, it, vi } from "vitest";
import { ClientMessageSchema } from "#/types";
import { chatReducer, initialState } from "#/hooks/use-chat";
import type { ServerMessage } from "~/lib/chat";
import { parseInvite } from "~/lib/endpoint";
import { connectRemote } from "~/lib/transport";

describe("Yukino invitations", () => {
  it.each([
    [
      "http://192.168.1.2:18888/#token=abc",
      "ws://192.168.1.2:18888/ws?token=abc",
    ],
    ["http://[fd12::5]:8123/#token=ts", "ws://[fd12::5]:8123/ws?token=ts"],
    [
      "https://cloud.example:9443/#token=ab_-",
      "wss://cloud.example:9443/ws?token=ab_-",
    ],
    ["wss://cloud.example/ws?token=ts", "wss://cloud.example/ws?token=ts"],
    [
      "http://127.0.0.1:12345/#token=local",
      "ws://127.0.0.1:12345/ws?token=local",
    ],
  ])("derives a socket for %s", (input, expected) => {
    const endpoint = parseInvite(input);
    expect(endpoint.socket).toBe(expected);
    expect(endpoint.auth).toBe(
      expected.replace(/^ws/, "http").replace("/ws?", "/auth?"),
    );
    expect(endpoint.host).not.toContain("token");
  });
  it.each([
    "invalid",
    "https://example.org/",
    "http://0.0.0.0:18888/#token=x",
    "http://172.32.0.1/#token=x",
    "http://192.168.0.1.example.org/#token=x",
    "https://user:password@test/#token=x",
    "file:///ws?token=x",
    "https://example.org/path/#token=x",
  ])("rejects %s", (input) => {
    expect(() => parseInvite(input)).toThrow();
  });
});

class TestSocket {
  static OPEN = 1;
  static sockets: TestSocket[] = [];
  readyState = 0;
  onopen?: () => void;
  onclose?: () => void;
  onmessage?: (event: { data: string }) => void;
  send = vi.fn<(raw: string) => void>();
  constructor() {
    TestSocket.sockets.push(this);
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  close() {
    this.readyState = 3;
    this.onclose?.();
  }
  receive(data: unknown) {
    this.onmessage?.({ data: JSON.stringify(data) });
  }
}

function setup() {
  vi.useFakeTimers();
  TestSocket.sockets = [];
  vi.stubGlobal("WebSocket", TestSocket);
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) =>
    setTimeout(fn, 16),
  );
  vi.stubGlobal("cancelAnimationFrame", clearTimeout);
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ status: 204 }));
  const events: ServerMessage[] = [];
  const status = vi.fn();
  const client = connectRemote(
    parseInvite("https://example.org/#token=abc"),
    (msg) => events.push(msg),
    status,
  );
  const socket = TestSocket.sockets[0];
  socket.open();
  return { socket, client, events, status };
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("validates frames, batches streaming text and preserves the order of tool results", () => {
  const { socket, client, events } = setup();
  socket.receive({ type: "stream_text", data: { text: 42 } });
  for (const text of ["Hel", "lo"])
    socket.receive({ type: "stream_text", data: { text } });
  socket.receive({
    type: "tool_use",
    data: { toolId: "1", toolName: "Bash", args: { command: "pwd" } },
  });
  for (const output of ["a", "ab"])
    socket.receive({ type: "tool_output", data: { toolId: "1", output } });
  socket.receive({
    type: "permission_request",
    data: { id: "2", toolName: "Write", description: "File" },
  });
  expect(events.map((e) => e.type)).toEqual([
    "stream_text",
    "tool_use",
    "tool_output",
    "permission_request",
  ]);
  const state = events.reduce(
    (s, message) => chatReducer(s, { kind: "message", message }),
    initialState,
  );
  expect(state.items).toMatchObject([
    { kind: "assistant", content: "Hello" },
    { kind: "tool", output: "ab" },
    { kind: "permission", responded: false },
  ]);
  expect(
    client.send({
      type: "permission_response",
      data: { id: "2", response: "deny" },
    }),
  ).toBe(true);
  expect(socket.send).toHaveBeenCalledWith(
    '{"type":"permission_response","data":{"id":"2","response":"deny"}}',
  );
  client.close();
});

it("does not replay offline actions or deliver stale frames after reconnect", async () => {
  const { socket, client, events } = setup();
  socket.close();
  expect(client.send({ type: "cancel", data: null })).toBe(false);
  await vi.advanceTimersByTimeAsync(3001);
  const replacement = TestSocket.sockets[1];
  replacement.open();
  socket.receive({ type: "clear", data: null });
  replacement.receive({ type: "stream_text", data: { text: "late" } });
  expect(replacement.send).not.toHaveBeenCalled();
  client.close();
  await vi.advanceTimersByTimeAsync(30000);
  expect(events).toEqual([]);
  expect(TestSocket.sockets).toHaveLength(2);
});

it("stops retrying an expired invitation", async () => {
  const { socket, status, client } = setup();
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ status: 401 }));
  socket.close();
  await vi.advanceTimersByTimeAsync(30000);
  expect(status).toHaveBeenLastCalledWith("unauthorized");
  expect(TestSocket.sockets).toHaveLength(1);
  client.close();
});

it("routes concurrent file and MCP App responses without adding transcript items", async () => {
  const { socket, client, events } = setup();
  const read = client.requestFile({ op: "read", path: "foo.ts" });
  const call = client.requestApp("tool-1", {
    method: "call_tool",
    params: { name: "search", arguments: { query: "test" } },
  });
  const [file, app] = socket.send.mock.calls.map(([raw]) =>
    ClientMessageSchema.parse(JSON.parse(raw)),
  );
  if (file.type !== "workspace_request" || app.type !== "mcp_app_request") {
    throw new Error("Unexpected request order");
  }
  expect(file).toMatchObject({
    type: "workspace_request",
    data: { op: "read", path: "foo.ts" },
  });
  expect(app).toMatchObject({
    type: "mcp_app_request",
    data: { method: "call_tool", appId: "tool-1" },
  });
  socket.receive({
    type: "mcp_app_response",
    data: { requestId: app.data.requestId, result: { content: [] } },
  });
  socket.receive({
    type: "workspace_response",
    data: {
      requestId: file.data.requestId,
      result: { op: "read", content: "hello", version: "v1" },
    },
  });
  await expect(call).resolves.toEqual({ content: [] });
  await expect(read).resolves.toEqual({
    op: "read",
    content: "hello",
    version: "v1",
  });
  expect(events).toEqual([]);
  client.close();
});

it("rejects pending operations on disconnect and never resends a write", async () => {
  const { socket, client } = setup();
  const write = client.requestFile({
    op: "save",
    path: "hello",
    version: "old",
    content: "new",
  });
  const request = client.requestApp("tool", {
    method: "read_resource",
    params: { uri: "ui://test" },
  });
  socket.close();
  await expect(write).rejects.toThrow("disconnected");
  await expect(request).rejects.toThrow();
  await vi.advanceTimersByTimeAsync(3001);
  const next = TestSocket.sockets[1];
  next.open();
  expect(next.send).not.toHaveBeenCalled();
  client.close();
});

it("rejects file errors and ignores late replies to timed out requests", async () => {
  const { socket, client } = setup();
  const save = client.requestFile({
    op: "save",
    path: "a",
    content: "b",
    version: "v1",
  });
  socket.receive({
    type: "workspace_response",
    data: { requestId: "1", result: { op: "error", message: "Conflict" } },
  });
  await expect(save).rejects.toThrow("Conflict");
  const read = client.requestFile({ op: "read", path: "a" });
  const timeout = expect(read).rejects.toThrow("timed out");
  await vi.advanceTimersByTimeAsync(20001);
  await timeout;
  socket.receive({
    type: "workspace_response",
    data: {
      requestId: "2",
      result: { op: "read", content: "late", version: "v1" },
    },
  });
  client.close();
});

it("rejects blank messages at the socket and skips empty replay bubbles", () => {
  const { socket, client, events } = setup();
  for (const content of [
    "",
    "  \n\t",
    "\u200B",
    "<system-reminder>internal</system-reminder>",
  ]) {
    socket.receive({ type: "replay_user", data: { content } });
    socket.receive({ type: "replay_assistant", data: { content } });
  }
  for (const content of ["", "  \n\t", "\u200B"]) {
    expect(client.send({ type: "user_message", data: { content } })).toBe(
      false,
    );
  }
  expect(socket.send).not.toHaveBeenCalled();
  socket.receive({
    type: "replay_user",
    data: {
      content: 'Read @a.ts\n\n<file path="a.ts">\nprivate file\n</file>',
    },
  });
  expect(events).toEqual([
    { type: "replay_user", data: { content: "Read @a.ts" } },
  ]);
  client.close();
});

it("hides internal branch labels while retaining navigation identifiers", () => {
  const { socket, client, events } = setup();
  const row = {
    id: "leaf",
    label: "Explain <div> in HTML",
    detail: "role:user · leaf",
    current: true,
    onCurrentPath: true,
    depth: 2,
    folded: false,
    hasChildren: false,
  };
  socket.receive({
    type: "session_tree",
    data: {
      leafId: "leaf",
      rows: [
        {
          ...row,
          id: "hidden",
          label: "<system-reminder>\nprivate instructions\n</system-reminder>",
        },
        { ...row, id: "cut", label: "<system-reminder>\ntruncated" },
        row,
      ],
    },
  });
  expect(events).toEqual([
    { type: "session_tree", data: { leafId: "leaf", rows: [row] } },
  ]);
  client.close();
});
