import { once } from "node:events";
import { existsSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { Writable } from "node:stream";

import {
  client,
  methods,
  ndJsonStream,
  PROTOCOL_VERSION,
  type ClientApp,
  type RequestPermissionRequest,
  type RequestPermissionResponse,
  type SessionNotification,
} from "@agentclientprotocol/sdk";
import { expect, it, vi } from "vitest";
import { z } from "zod";

import {
  reply,
  startProviderCli,
  toolReply,
  type ProviderHandler,
} from "./fixtures/rpc-cli.js";

import { MAX_TOKENS_RECOVERY_PROMPT } from "@/agent/prompts.js";
import { SessionManager } from "@/session/manager.js";
import { closeYukinoDatabase } from "@/storage/sqlite.js";

const sessionMethods = methods.agent.session;

async function acpCli(
  app: ClientApp,
  handler: ProviderHandler,
  options?: Parameters<typeof startProviderCli>[2],
) {
  const fixture = await startProviderCli(["--acp"], handler, options);
  const { child } = fixture;
  let stdout = "";
  let stderr = "";
  child.stderr.setEncoding("utf8").on("data", (chunk: string) => {
    stderr += chunk;
  });
  const input = new ReadableStream<Uint8Array>({
    start(controller) {
      child.stdout.on("data", (bytes: Buffer) => {
        stdout += bytes.toString();
        controller.enqueue(bytes);
      });
      child.stdout.once("end", () => {
        controller.close();
      });
      child.stdout.once("error", (error) => {
        controller.error(error);
      });
    },
    cancel() {
      child.stdout.destroy();
    },
  });
  const closed = once(child, "close");
  const connection = app.connect(
    ndJsonStream(Writable.toWeb(child.stdin), input),
  );
  const timeout = setTimeout(() => {
    connection.close(new Error(`ACP fixture timed out: ${stderr}`));
  }, 15_000);
  return {
    ...fixture,
    agent: connection.agent,
    async dispose() {
      child.stdin.end();
      const kill = setTimeout(() => child.kill("SIGKILL"), 3000);
      try {
        expect(await closed, stderr).toEqual([0, null]);
        expect(fixture.providerErrors).toEqual([]);
        expect(stdout).not.toContain(fixture.credential);
        for (const line of stdout.trimEnd().split("\n")) {
          const message: unknown = JSON.parse(line);
          expect(message).toMatchObject({ jsonrpc: "2.0" });
        }
      } finally {
        clearTimeout(kill);
        clearTimeout(timeout);
        await fixture.dispose();
      }
    },
  };
}

it("streams an ACP prompt over stdio and reopens its saved conversation", async () => {
  const updates: SessionNotification[] = [];
  const app = client().onNotification(
    methods.client.session.update,
    ({ params }) => {
      updates.push(params);
    },
  );
  const fixture = await acpCli(
    app,
    (_request, response) => {
      reply(response, { role: "assistant", content: "ACP_OK" });
    },
    {
      extraProviders: [
        {
          name: "local",
          model: "other-model",
          protocol: "openai-compat",
          base_url: "http://127.0.0.1:1/v1",
          api_key: "fixture",
        },
        {
          name: "local",
          model: "local",
          protocol: "openai-compat",
          base_url: "http://127.0.0.1:2/v1",
          api_key: "fixture",
        },
      ],
    },
  );
  const { agent, cwd } = fixture;
  try {
    await expect(
      agent.request(methods.agent.initialize, {
        protocolVersion: PROTOCOL_VERSION,
      }),
    ).resolves.toMatchObject({
      protocolVersion: 1,
      agentInfo: { name: "yukino" },
      agentCapabilities: { loadSession: true, mcpCapabilities: { http: true } },
    });
    await expect(
      agent.request(sessionMethods.new, { cwd: "relative", mcpServers: [] }),
    ).rejects.toMatchObject({ code: -32602 });
    const { sessionId, configOptions } = await agent.request(
      sessionMethods.new,
      { cwd, mcpServers: [] },
    );
    const modelConfig = z
      .object({
        id: z.string(),
        category: z.literal("model"),
        currentValue: z.string(),
        options: z.array(z.object({ name: z.string(), value: z.string() })),
      })
      .parse(configOptions?.[0]);
    expect(modelConfig.options).toHaveLength(3);
    expect(new Set(modelConfig.options.map(({ value }) => value)).size).toBe(3);
    expect(new Set(modelConfig.options.map(({ name }) => name)).size).toBe(3);
    for (const { value } of modelConfig.options.filter(
      ({ value }) => value !== modelConfig.currentValue,
    )) {
      await expect(
        agent.request(sessionMethods.setConfigOption, {
          sessionId,
          configId: modelConfig.id,
          value,
        }),
      ).resolves.toMatchObject({ configOptions: [{ currentValue: value }] });
    }
    await agent.request(sessionMethods.setConfigOption, {
      sessionId,
      configId: modelConfig.id,
      value: modelConfig.currentValue,
    });
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId,
        prompt: [{ type: "audio", mimeType: "audio/wav", data: "AA==" }],
      }),
    ).rejects.toMatchObject({ code: -32602 });
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId,
        prompt: [
          { type: "text", text: "雪 ACP prompt" },
          {
            type: "resource_link",
            name: "example.txt",
            uri: "file:///example.txt",
          },
          { type: "image", mimeType: "image/png", data: "aW1hZ2U=" },
          {
            type: "resource",
            resource: { uri: "file:///notes.txt", text: "attached notes" },
          },
        ],
      }),
    ).resolves.toEqual({ stopReason: "end_turn" });
    expect(
      updates.find(
        ({ update }) => update.sessionUpdate === "agent_message_chunk",
      ),
    ).toMatchObject({
      sessionId,
      update: {
        sessionUpdate: "agent_message_chunk",
        content: { type: "text", text: "ACP_OK" },
      },
    });
    expect(
      updates.find(({ update }) => update.sessionUpdate === "usage_update")
        ?.update,
    ).toMatchObject({ used: 20 });
    const wire = JSON.stringify(fixture.requests[0].messages);
    expect(wire).toContain("file:///example.txt");
    expect(wire).toContain("data:image/png;base64,aW1hZ2U=");
    expect(wire).toContain("attached notes");
    const listed = await agent.request(sessionMethods.list, { cwd });
    expect(listed.sessions).toHaveLength(1);
    expect(listed.sessions[0]).toMatchObject({ sessionId, cwd });
    expect(listed.sessions[0]?.title).toContain("雪 ACP prompt");
    await agent.request(sessionMethods.close, { sessionId });
    updates.length = 0;
    await agent.request(sessionMethods.load, {
      sessionId,
      cwd,
      mcpServers: [],
    });
    expect(updates.map(({ update }) => update.sessionUpdate)).toContain(
      "agent_message_chunk",
    );
    await agent.request(sessionMethods.close, { sessionId });
    updates.length = 0;
    await agent.request(sessionMethods.resume, {
      sessionId,
      cwd,
      mcpServers: [],
    });
    expect(updates).toEqual([]);
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId,
        prompt: [{ type: "text", text: "follow up" }],
      }),
    ).resolves.toEqual({ stopReason: "end_turn" });
    expect(JSON.stringify(fixture.requests[1].messages)).toContain(
      "雪 ACP prompt",
    );
  } finally {
    await fixture.dispose();
  }
});

it("rejects saved-session restores and keeps an in-memory conversation intact when MCP settings change", async () => {
  const fixture = await acpCli(
    client(),
    (_request, response) => {
      reply(response, { role: "assistant", content: "MEMORY_OK" });
    },
    { args: ["--no-persist", "--no-project-resources", "--no-tools"] },
  );
  const { agent, cwd } = fixture;
  vi.stubEnv("YUKINO_TEST_HOME", fixture.home);
  try {
    const saved = SessionManager.create(cwd);
    saved.append({ role: "user", content: "Saved conversation" });
    const revision = saved.revision;
    await agent.request(methods.agent.initialize, {
      protocolVersion: PROTOCOL_VERSION,
    });
    const { sessionId } = await agent.request(sessionMethods.new, {
      cwd,
      mcpServers: [],
    });
    await agent.request(sessionMethods.prompt, {
      sessionId,
      prompt: [{ type: "text", text: "In memory" }],
    });
    const changed = [
      { name: "different", command: process.execPath, args: [], env: [] },
    ];
    for (const method of [sessionMethods.load, sessionMethods.resume]) {
      await expect(
        agent.request(method, { sessionId: saved.id, cwd, mcpServers: [] }),
      ).rejects.toMatchObject({ code: -32602 });
      await expect(
        agent.request(method, { sessionId, cwd, mcpServers: changed }),
      ).rejects.toMatchObject({ code: -32602 });
      await agent.request(method, { sessionId, cwd, mcpServers: [] });
    }
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId,
        prompt: [{ type: "text", text: "Follow up" }],
      }),
    ).resolves.toEqual({ stopReason: "end_turn" });
    expect(JSON.stringify(fixture.requests[1].messages)).toContain("In memory");
    saved.refresh();
    expect(saved.revision).toBe(revision);
  } finally {
    closeYukinoDatabase();
    vi.unstubAllEnvs();
    await fixture.dispose();
  }
});

it("keeps output-limit continuation prompts in model context and out of user history", async () => {
  const updates: SessionNotification[] = [];
  const app = client().onNotification(
    methods.client.session.update,
    ({ params }) => {
      updates.push(params);
    },
  );
  const fixture = await acpCli(app, (_request, response, number) => {
    reply(
      response,
      { role: "assistant", content: `Response ${String(number)}` },
      number === 1 ? "length" : "stop",
    );
  });
  const { agent, cwd } = fixture;
  try {
    await agent.request(methods.agent.initialize, {
      protocolVersion: PROTOCOL_VERSION,
    });
    const { sessionId } = await agent.request(sessionMethods.new, {
      cwd,
      mcpServers: [],
    });
    await agent.request(sessionMethods.prompt, {
      sessionId,
      prompt: [{ type: "text", text: "Start" }],
    });
    expect(
      fixture.requests[1].messages.some(
        ({ content }) => content === MAX_TOKENS_RECOVERY_PROMPT,
      ),
    ).toBe(true);
    await agent.request(sessionMethods.prompt, {
      sessionId,
      prompt: [{ type: "text", text: MAX_TOKENS_RECOVERY_PROMPT }],
    });
    await agent.request(sessionMethods.close, { sessionId });
    updates.length = 0;
    await agent.request(sessionMethods.load, {
      sessionId,
      cwd,
      mcpServers: [],
    });
    expect(
      updates.flatMap(({ update }) =>
        update.sessionUpdate === "user_message_chunk" &&
        update.content.type === "text"
          ? [update.content.text]
          : [],
      ),
    ).toEqual(["Start", MAX_TOKENS_RECOVERY_PROMPT]);
    await agent.request(sessionMethods.prompt, {
      sessionId,
      prompt: [{ type: "text", text: "Continue" }],
    });
    expect(
      fixture.requests[3].messages.filter(
        ({ content }) => content === MAX_TOKENS_RECOVERY_PROMPT,
      ),
    ).toHaveLength(2);
  } finally {
    await fixture.dispose();
  }
});

it("starts an editor-supplied stdio MCP server in its ACP workspace", async () => {
  const fixture = await acpCli(client(), (_request, response) => {
    reply(response, { role: "assistant", content: "READY" });
  });
  const { agent, cwd } = fixture;
  const mcp = `
    const rl = require("node:readline").createInterface({ input: process.stdin });
    rl.on("line", (line) => {
      const { method, id, params } = JSON.parse(line);
      if (method === "initialize") {
        require("node:fs").writeFileSync("mcp-started", process.env.ACP_FIXTURE);
      }
      if (id !== undefined) {
        const result = method === "initialize"
          ? { protocolVersion: params.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: "fixture", version: "1.0.0" } }
          : { tools: [] };
        console.log(JSON.stringify({ jsonrpc: "2.0", id, result }));
      }
    });`;
  try {
    await agent.request(methods.agent.initialize, {
      protocolVersion: PROTOCOL_VERSION,
    });
    const { sessionId } = await agent.request(sessionMethods.new, {
      cwd,
      mcpServers: [
        {
          name: "fixture",
          command: process.execPath,
          args: ["-e", mcp],
          env: [{ name: "ACP_FIXTURE", value: "session-$ACP_UNDEFINED" }],
        },
      ],
    });
    expect(await readFile(join(cwd, "mcp-started"), "utf8")).toBe(
      "session-$ACP_UNDEFINED",
    );
    await agent.request(sessionMethods.close, { sessionId });
  } finally {
    await fixture.dispose();
  }
});

it("cancels a pending tool approval before settling the turn and keeps other sessions usable", async () => {
  const asked = Promise.withResolvers<RequestPermissionRequest>();
  const answer = Promise.withResolvers<RequestPermissionResponse>();
  const updates: SessionNotification[] = [];
  const app = client()
    .onRequest(methods.client.session.requestPermission, ({ params }) => {
      asked.resolve(params);
      return answer.promise;
    })
    .onNotification(methods.client.session.update, ({ params }) => {
      updates.push(params);
    });
  const fixture = await acpCli(
    app,
    (_request, response, number) => {
      if (number === 1) {
        toolReply(response, "WriteFile", {
          file_path: "must-not-exist.txt",
          content: "cancelled",
        });
      } else {
        reply(response, { role: "assistant", content: "READY" });
      }
    },
    { args: ["--no-project-resources", "--tools", "WriteFile"] },
  );
  const { agent, cwd } = fixture;
  try {
    await agent.request(methods.agent.initialize, {
      protocolVersion: PROTOCOL_VERSION,
    });
    const first = await agent.request(sessionMethods.new, {
      cwd,
      mcpServers: [],
    });
    const second = await agent.request(sessionMethods.new, {
      cwd,
      mcpServers: [],
    });
    const pending = agent.request(sessionMethods.prompt, {
      sessionId: first.sessionId,
      prompt: [{ type: "text", text: "try writing" }],
    });
    void pending.catch(() => undefined);
    const permission = await Promise.race([
      asked.promise,
      pending.then(() => {
        throw new Error(
          `Turn completed before requesting permission: ${JSON.stringify(updates)}`,
        );
      }),
    ]);
    const { toolCallId } = permission.toolCall;
    expect(permission).toMatchObject({
      sessionId: first.sessionId,
      toolCall: {
        kind: "edit",
        locations: [{ path: join(cwd, "must-not-exist.txt") }],
      },
    });
    expect(
      z
        .object({ toolCallId: z.string() })
        .parse(
          updates.find(({ update }) => update.sessionUpdate === "tool_call")
            ?.update,
        ).toolCallId,
    ).toBe(toolCallId);
    const nextPrompt = [{ type: "text" as const, text: "check availability" }];
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId: first.sessionId,
        prompt: nextPrompt,
      }),
    ).rejects.toMatchObject({ code: -32600 });
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId: second.sessionId,
        prompt: nextPrompt,
      }),
    ).resolves.toEqual({ stopReason: "end_turn" });
    await agent.notify(sessionMethods.cancel, { sessionId: first.sessionId });
    await expect(pending).resolves.toEqual({ stopReason: "cancelled" });
    expect(existsSync(join(cwd, "must-not-exist.txt"))).toBe(false);
    expect(
      updates.find(
        ({ update }) =>
          update.sessionUpdate === "tool_call_update" &&
          update.toolCallId === toolCallId &&
          update.status === "failed",
      ),
    ).toMatchObject({
      sessionId: first.sessionId,
      update: {
        sessionUpdate: "tool_call_update",
        toolCallId,
        status: "failed",
      },
    });
    answer.resolve({ outcome: { outcome: "cancelled" } });
    await expect(
      agent.request(sessionMethods.prompt, {
        sessionId: first.sessionId,
        prompt: nextPrompt,
      }),
    ).resolves.toEqual({ stopReason: "end_turn" });
  } finally {
    answer.resolve({ outcome: { outcome: "cancelled" } });
    await fixture.dispose();
  }
});
