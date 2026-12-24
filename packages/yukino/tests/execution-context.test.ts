import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";

import { forceCompact } from "@/compact/compact.js";
import {
  ProviderConfigSchema,
  type ProviderConfig,
} from "@/config/provider-config.js";
import { ConversationManager } from "@/conversation/index.js";
import { type LLMClient } from "@/llm/client.js";
import type { StreamEvent } from "@/llm/events.js";
import { MemoryConsolidator } from "@/memory/consolidation.js";
import { MemoryExtractor } from "@/memory/extractor.js";
import { MemoryManager } from "@/memory/manager.js";
import {
  getExecutionContext,
  withExecutionContext,
  type ExecutionContext,
} from "@/runtime/context.js";
import { createAgentRuntime } from "@/runtime/factory.js";
import { createAgentSession, type AgentSession } from "@/sdk/index.js";
import { getSessionLockPath, getTranscriptIndex } from "@/session/records.js";
import { getYukinoDir, projectPath, sessionPath } from "@/storage/index.js";
import { BUILTIN_AGENTS } from "@/subagent/constants.js";
import { spawnSubagent } from "@/subagent/spawn.js";
import { ToolRegistry } from "@/tools/registry.js";

const sessions: AgentSession[] = [];
afterEach(async () => {
  await Promise.all(sessions.splice(0).map((session) => session.dispose()));
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const usage = {
  inputTokens: 10,
  outputTokens: 2,
  cacheReadInputTokens: 0,
  cacheCreationInputTokens: 0,
};
const end: StreamEvent = { type: "stream_end", stopReason: "end_turn", usage };
function provider(): ProviderConfig {
  return ProviderConfigSchema.parse({
    name: "fixture-provider",
    model: "opaque-model",
    protocol: "openai",
    api_key: "offline",
    base_url: "https://example.invalid",
    price: {
      currency: "USD",
      input: 10,
      output: 2,
      cache_read: 0.1,
      cache_write: 12,
      source: "fixture",
      effective_at: "2025-01-01T00:00:00Z",
    },
  });
}
function directory(): string {
  const cwd = join(dirname(getYukinoDir()), "execution-project");
  mkdirSync(cwd, { recursive: true });
  return cwd;
}
function owner(agentId = "leader"): ExecutionContext {
  const scope = { sessionId: "root" };
  return {
    sessionId: scope.sessionId,
    runId: "leader-turn",
    agentId,
    purpose: "main",
    scope,
  };
}
function client(seen: ExecutionContext[], text = "NONE"): LLMClient {
  return {
    setSystemPrompt() {},
    async *stream() {
      const context = getExecutionContext();
      if (!context) {
        throw new Error("Missing execution owner");
      }
      seen.push(context);
      await Promise.resolve();
      yield { type: "text_delta", text };
      yield end;
    },
  };
}
async function drain(iterator: AsyncGenerator): Promise<void> {
  for await (const _event of iterator) {
    /* consume actual iterator */
  }
}

async function session(
  options: Parameters<typeof createAgentSession>[0],
): Promise<AgentSession> {
  const result = await createAgentSession({
    cwd: directory(),
    persist: false,
    tools: [],
    ...options,
  });
  sessions.push(result.session);
  return result.session;
}

describe("execution context integration", () => {
  it("retains explicit teammate ownership across mailbox polling from another ALS context", async () => {
    const cwd = directory();
    const parent = owner();
    const foreign = owner("foreign");
    const seen: ExecutionContext[] = [];
    const runtime = await createAgentRuntime({
      provider: provider(),
      client: client(seen),
      cwd,
      persist: false,
      executionContext: parent,
      registry: new ToolRegistry(),
      enableCoordinatorMode: false,
      memoryEnabled: false,
      loadProjectResources: false,
    });
    try {
      const tool = runtime.registry.get("Agent");
      expect(tool).toBeDefined();
      const result = await withExecutionContext(parent, () =>
        tool?.execute(
          { cwd, permissionChecker: runtime.checker },
          {
            kind: "teammate",
            description: "worker",
            prompt: "first task",
          },
        ),
      );
      expect(result?.isError).toBe(false);
      await vi.waitFor(() => {
        expect(seen).toHaveLength(1);
      });
      const team = runtime.teamManager.resolveTeam();
      expect(team).toBeDefined();
      await withExecutionContext(foreign, () =>
        team?.sendMessage("leader", "worker", "second task"),
      );
      await vi.waitFor(
        () => {
          expect(seen).toHaveLength(2);
        },
        { timeout: 4000 },
      );
      expect(seen).toHaveLength(2);
      expect(
        seen.every(
          (context) =>
            context.scope === parent.scope &&
            context.sessionId === "root" &&
            context.parentRunId === parent.runId &&
            context.purpose === "subagent",
        ),
      ).toBe(true);
      expect(seen[0].agentId).toBe(seen[1].agentId);
      expect(seen[0].runId).not.toBe(seen[1].runId);

      expect(existsSync(sessionPath(seen[0].agentId, "transcript"))).toBe(
        false,
      );
    } finally {
      await runtime.dispose();
    }
    expect(existsSync(sessionPath(seen[0].agentId))).toBe(false);
    expect(runtime.goalManager?.get()).toBeNull();
  });

  it("auto-compacts a real delegated loop as a child of the delegated run", async () => {
    const parent = owner();
    const seen: ExecutionContext[] = [];
    const config = ProviderConfigSchema.parse({
      ...provider(),
      context_window: 12000,
      max_output_tokens: 1000,
    });
    const conv = new ConversationManager();
    for (let i = 0; i < 10; i++) {
      conv.addUserMessage("prefix".repeat(2000));
    }
    for (let i = 0; i < 6; i++) {
      conv.addUserMessage(`recent ${i}`);
    }
    const registry = new ToolRegistry();
    await withExecutionContext(parent, () =>
      spawnSubagent(
        BUILTIN_AGENTS[0],
        "task",
        client(seen),
        registry,
        config,
        directory(),
        undefined,
        undefined,
        undefined,
        undefined,
        { persist: false, contextSnapshot: conv },
      ),
    );
    expect(seen.map((context) => context.purpose)).toEqual([
      "compaction",
      "subagent",
    ]);
    expect(seen[0].parentRunId).toBe(seen[1].runId);
    expect(seen[0].agentId).toBe(seen[1].agentId);
    expect(seen[1].parentRunId).toBe(parent.runId);

    await registry.dispose();
  });

  it("keeps independent memory helpers ephemeral when no owner is bound", async () => {
    const seen: ExecutionContext[] = [];
    const extractor = new MemoryExtractor(client(seen), directory());
    try {
      await extractor.extract("standalone summary");
      expect(seen).toHaveLength(1);
      expect(seen[0].purpose).toBe("memory");
      expect(seen[0].parentRunId).toBeUndefined();

      expect(seen[0].sessionId).toBe(seen[0].scope.sessionId);
    } finally {
      await extractor.dispose();
    }
  });

  it("keeps independent compaction helpers ephemeral and correctly attributed", async () => {
    const seen: ExecutionContext[] = [];
    const conv = new ConversationManager();
    for (let i = 0; i < 10; i++) {
      conv.addUserMessage(`message ${i}`);
      conv.addAssistantFull(`reply ${i}`, [], []);
    }
    expect(
      (await forceCompact(conv, client(seen), null, [], [])).compacted,
    ).toBe(true);
    expect(seen[0].purpose).toBe("compaction");
    expect(seen[0].parentRunId).toBeUndefined();
  });

  it("attributes selector, extraction, consolidation and compaction without transcripts or exit listeners", async () => {
    const cwd = directory();
    const memDir = projectPath(cwd, "memory");
    mkdirSync(memDir, { recursive: true });
    writeFileSync(
      join(memDir, "fixture.md"),
      "---\nname: fixture\ndescription: fixture\ntype: project\n---\nfixture memory\n",
    );
    const parent = owner();
    const seen: ExecutionContext[] = [];
    const measured = client(seen);
    const extractor = new MemoryExtractor(measured, cwd);
    const consolidator = new MemoryConsolidator(measured, cwd);
    const handlers = ["SIGINT", "SIGTERM", "exit"].map((signal) =>
      process.listenerCount(signal),
    );
    try {
      await withExecutionContext(parent, async () => {
        await new MemoryManager(cwd).findRelevantMemories("fixture", measured);
        await extractor.extract("conversation summary");
        await consolidator.run(memDir, []);
        const conv = new ConversationManager();
        for (let i = 0; i < 10; i++) {
          conv.addUserMessage(`message ${i}`);
          conv.addAssistantFull(`reply ${i}`, [], []);
        }
        expect(
          (await forceCompact(conv, measured, null, [], [])).compacted,
        ).toBe(true);
      });
      expect(seen.map((context) => context.purpose)).toEqual([
        "memory",
        "memory",
        "memory",
        "compaction",
      ]);
      expect(
        seen.every(
          (context) =>
            context.scope === parent.scope &&
            context.agentId === parent.agentId &&
            context.parentRunId === parent.runId,
        ),
      ).toBe(true);
      expect(new Set(seen.map((context) => context.runId)).size).toBe(4);

      expect(
        ["SIGINT", "SIGTERM", "exit"].map((signal) =>
          process.listenerCount(signal),
        ),
      ).toEqual(handlers);
    } finally {
      await Promise.all([extractor.dispose(), consolidator.dispose()]);
    }
  });

  it("keeps the latest queued memory request's owner instead of the draining request's ALS", async () => {
    const a = owner("A");
    const b = { ...a, runId: "second-turn", agentId: "B" };
    const seen: ExecutionContext[] = [];
    let release = (): void => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const raw: LLMClient = {
      setSystemPrompt() {},
      async *stream() {
        const context = getExecutionContext();
        if (!context) {
          throw new Error("Missing execution owner");
        }
        seen.push(context);
        if (seen.length === 1) {
          await gate;
        }
        yield { type: "text_delta", text: "NONE" };
        yield end;
      },
    };
    const extractor = new MemoryExtractor(raw, directory());
    try {
      const first = withExecutionContext(a, () => extractor.extract("A"));
      await vi.waitFor(() => {
        expect(seen).toHaveLength(1);
      });
      await withExecutionContext(b, () => extractor.extract("B"));
      release();
      await first;
      expect(
        seen.map((context) => [context.agentId, context.parentRunId]),
      ).toEqual([
        ["A", a.runId],
        ["B", b.runId],
      ]);
    } finally {
      release();
      await extractor.dispose();
    }
  });

  it("binds a runtime iterator consumed outside ALS and rejects nonpersistent Goals without writes", async () => {
    const parent = owner();
    const seen: ExecutionContext[] = [];
    const runtime = await createAgentRuntime({
      provider: provider(),
      client: client(seen),
      cwd: directory(),
      persist: false,
      executionContext: parent,
      enableCoordinatorMode: false,
      memoryEnabled: false,
      loadProjectResources: false,
      toolNames: [],
    });
    try {
      const iterator = withExecutionContext(parent, () =>
        runtime.run("prompt", {
          onPermissionRequest: () => Promise.resolve("deny"),
        }),
      );
      await drain(iterator);
      expect(seen[0]).toMatchObject({
        runId: parent.runId,
        sessionId: parent.sessionId,
      });
      await expect(
        drain(
          runtime.run("/goal test", {
            onPermissionRequest: () => Promise.resolve("deny"),
          }),
        ),
      ).resolves.toBeUndefined();
      expect(
        getTranscriptIndex(getSessionLockPath(runtime.cwd, runtime.sessionId)),
      ).toBeUndefined();
    } finally {
      await runtime.dispose();
    }
  });
});

describe("SDK warming owner wiring", () => {
  it("makes no auxiliary calls by default, or after explicit stop and disposal", async () => {
    vi.useFakeTimers();
    const seen: ExecutionContext[] = [];
    const host = await session({
      client: client(seen),
      provider: provider(),
      systemPrompt: "system",
    });
    await host.prompt("foreground");
    await vi.advanceTimersByTimeAsync(10_000);
    expect(seen).toHaveLength(1);
    await host.stopWarming();
    host.resumeWarming();
    await vi.advanceTimersByTimeAsync(10_000);
    await host.dispose();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(seen).toHaveLength(1);
  });

  it("warms verified replayable requests under the foreground execution scope", async () => {
    vi.useFakeTimers();
    const config = ProviderConfigSchema.parse({
      ...provider(),
      cache: {
        mode: "short",
        capabilities: {
          verified: true,
          mapping: "openai_retention",
          short: { ttl_seconds: 300, min_tokens: 10 },
          replayable: true,
        },
      },
      warming: {
        mode: "idle",
        reuse_probability: 1,
        frequency_ms: 10,
        max_idle_ms: 1000,
        net_benefit_threshold: 0,
      },
    });
    const seen: ExecutionContext[] = [];
    const raw: LLMClient = {
      supportsCacheWarming: true,
      setSystemPrompt() {},
      async *stream(_conv, _tools, _signal, options) {
        const context = getExecutionContext();
        if (!context) {
          throw new Error("Missing execution owner");
        }
        seen.push(context);
        await Promise.resolve();
        if (options?.warming) {
          expect(options).toMatchObject({
            maxRetries: 0,
            maxOutputTokens: 1,
            warming: true,
          });
        }
        yield { type: "text_delta", text: "done" };
        yield {
          type: "stream_end",
          stopReason: "end_turn",
          usage: {
            inputTokens: 0,
            outputTokens: 1,
            cacheReadInputTokens: 1000,
            cacheCreationInputTokens: 0,
          },
        };
      },
    };
    const host = await session({
      provider: config,
      client: raw,
      systemPrompt: "system",
    });
    await host.prompt("foreground");
    const messages = host.getMessages();
    await vi.advanceTimersByTimeAsync(10);
    expect(seen.map((context) => context.purpose)).toEqual([
      "main",
      "cache_warming",
    ]);
    expect(seen[1].scope).toBe(seen[0].scope);
    expect(seen[1].parentRunId).toBe(seen[0].runId);

    expect(host.getMessages()).toEqual(messages);
    await host.stopWarming();
    await vi.advanceTimersByTimeAsync(1000);
    expect(seen).toHaveLength(2);
    await host.dispose();
    await vi.advanceTimersByTimeAsync(1000);
    expect(seen).toHaveLength(2);
  });
});
