import { once } from "node:events";

import {
  client,
  methods,
  PROTOCOL_VERSION,
  type ClientConnection,
  type PromptRequest,
  type SessionNotification,
} from "@agentclientprotocol/sdk";
import { createWebSocketStream } from "@agentclientprotocol/sdk/experimental/ws-client";
import { expect, it } from "vitest";
import { WebSocket } from "ws";

import { reply, startProviderCli } from "./fixtures/rpc-cli.js";

import { parseAcpWebSocketAddress } from "@/acp/websocket.js";
import { cancelOnSignal } from "@/utils/cancel.js";

const sessions = methods.agent.session;

function upgradeStatus(url: URL, origin?: string): Promise<number | undefined> {
  return new Promise((resolve, reject) => {
    const socket = new WebSocket(url, { origin, handshakeTimeout: 5000 });
    socket.on("error", reject);
    socket.once("unexpected-response", (_request, response) => {
      response.resume();
      resolve(response.statusCode);
      socket.terminate();
    });
    socket.once("open", () => {
      socket.close();
      resolve(101);
    });
  });
}

it("defaults ACP WebSocket to loopback and accepts IPv6 and ephemeral bindings", () => {
  expect(parseAcpWebSocketAddress()).toEqual({
    host: "127.0.0.1",
    port: 18889,
  });
  expect(parseAcpWebSocketAddress("localhost")).toEqual({
    host: "localhost",
    port: 18889,
  });
  expect(parseAcpWebSocketAddress("0")).toEqual({ host: "127.0.0.1", port: 0 });
  expect(parseAcpWebSocketAddress("[::1]:0")).toEqual({ host: "::1", port: 0 });
  expect(() => parseAcpWebSocketAddress("0.0.0.0:0")).toThrow("loopback");
  expect(() => parseAcpWebSocketAddress("localhost:65536")).toThrow();
});

it("authenticates WebSocket clients, refreshes a shared saved session, and aborts an active turn at shutdown", async () => {
  const modelStarted = Promise.withResolvers<undefined>();
  const modelDisconnected = Promise.withResolvers<undefined>();
  const fixture = await startProviderCli(
    ["--acp-ws", "0"],
    (_request, response, number) => {
      if (number === 3) {
        response.once("close", () => {
          modelDisconnected.resolve(undefined);
        });
        modelStarted.resolve(undefined);
      } else {
        reply(response, { role: "assistant", content: "ACP_WS_OK" });
      }
    },
  );
  const { child, cwd } = fixture;
  const childClosed = once(child, "close");
  const listening = Promise.withResolvers<string>();
  let stderr = "";
  let stdout = "";
  child.stdout.setEncoding("utf8").on("data", (chunk: string) => {
    stdout += chunk;
  });
  child.stderr.setEncoding("utf8").on("data", (chunk: string) => {
    stderr += chunk;
    const address = /^ACP WebSocket listening at (ws:\/\/[^\r\n]+)\r?\n/m.exec(
      stderr,
    )?.[1];
    if (address) {
      listening.resolve(address);
    }
  });
  const deadline = AbortSignal.timeout(15_000);
  const connections: ClientConnection[] = [];
  const connect = async (url: URL, updates: SessionNotification[]) => {
    const connection = client()
      .onNotification(methods.client.session.update, ({ params }) => {
        updates.push(params);
      })
      .connect(createWebSocketStream(url.href, { WebSocket }));
    connections.push(connection);
    await expect(
      connection.agent.request(methods.agent.initialize, {
        protocolVersion: PROTOCOL_VERSION,
      }),
    ).resolves.toMatchObject({
      protocolVersion: 1,
      agentInfo: { name: "yukino" },
    });
    return connection;
  };
  try {
    await cancelOnSignal(async () => {
      const url = new URL(
        await Promise.race([
          listening.promise,
          childClosed.then(() => {
            throw new Error(`ACP WebSocket exited before listening: ${stderr}`);
          }),
        ]),
      );
      expect(url.hostname).toBe("127.0.0.1");
      expect(Number(url.port)).toBeGreaterThan(0);
      expect(url.pathname).toBe("/acp");
      expect(url.searchParams.get("token")).toBeTruthy();
      const noToken = new URL(url.pathname, url);
      const wrongPath = new URL(url);
      wrongPath.pathname = "/other";
      await expect(
        Promise.all([
          upgradeStatus(noToken),
          upgradeStatus(wrongPath),
          upgradeStatus(url, "http://unrelated.example"),
        ]),
      ).resolves.toEqual([401, 404, 403]);

      const firstUpdates: SessionNotification[] = [];
      const first = await connect(url, firstUpdates);
      const { sessionId } = await first.agent.request(sessions.new, {
        cwd,
        mcpServers: [],
      });
      const prompt: PromptRequest = {
        sessionId,
        prompt: [{ type: "text", text: "WebSocket prompt" }],
      };
      await expect(
        first.agent.request(sessions.prompt, prompt),
      ).resolves.toEqual({ stopReason: "end_turn" });
      expect(
        firstUpdates.find(
          ({ update }) => update.sessionUpdate === "usage_update",
        ),
      ).toMatchObject({ sessionId, update: { used: 20 } });

      const secondUpdates: SessionNotification[] = [];
      const second = await connect(url, secondUpdates);
      await expect(
        second.agent.request(sessions.prompt, prompt),
      ).rejects.toMatchObject({ code: -32002 });
      await second.agent.request(sessions.load, {
        cwd,
        sessionId,
        mcpServers: [],
      });
      expect(
        secondUpdates.find(
          ({ update }) => update.sessionUpdate === "agent_message_chunk",
        ),
      ).toMatchObject({
        sessionId,
        update: { content: { type: "text", text: "ACP_WS_OK" } },
      });
      const fresh = "A later prompt from the first connection";
      await first.agent.request(sessions.prompt, {
        sessionId,
        prompt: [{ type: "text", text: fresh }],
      });
      secondUpdates.length = 0;
      await second.agent.request(sessions.load, {
        cwd,
        sessionId,
        mcpServers: [],
      });
      expect(
        secondUpdates.find(
          ({ update }) =>
            update.sessionUpdate === "user_message_chunk" &&
            update.content.type === "text" &&
            update.content.text === fresh,
        )?.sessionId,
      ).toBe(sessionId);
      first.close();

      const pending = second.agent.request(sessions.prompt, prompt);
      void pending.catch(() => undefined);
      await Promise.race([
        modelStarted.promise,
        pending.then(() => {
          throw new Error("Model returned before the shutdown test");
        }),
      ]);
      expect(JSON.stringify(fixture.requests[2].messages)).toContain(fresh);
      child.kill("SIGTERM");
      await modelDisconnected.promise;
      await expect(childClosed).resolves.toEqual([143, null]);
      await expect(pending).rejects.toThrow();
      expect(stdout).toBe("");
      expect(fixture.providerErrors).toEqual([]);
    }, deadline);
  } finally {
    for (const connection of connections) {
      connection.close();
    }
    if (child.exitCode === null && child.signalCode === null) {
      child.kill("SIGKILL");
      await childClosed;
    }
    await fixture.dispose();
  }
});
