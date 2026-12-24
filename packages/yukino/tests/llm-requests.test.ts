import { afterEach, describe, expect, it, vi } from "vitest";

import {
  ProviderConfigSchema,
  type ProviderConfig,
} from "@/config/provider-config.js";
import { ConversationManager } from "@/conversation/index.js";
import { AnthropicClient } from "@/llm/anthropic.js";
import { createClient } from "@/llm/client.js";
import { ServerError } from "@/llm/errors.js";
import type { StreamEvent } from "@/llm/events.js";
import { OpenAIClient, OpenAICompatClient } from "@/llm/openai.js";

vi.mock("@/config/index.js", () => ({
  resolveAPIKey: (provider: ProviderConfig) => provider.api_key,
}));

const normalized = {
  inputTokens: 15,
  outputTokens: 7,
  cacheReadInputTokens: 5,
  cacheCreationInputTokens: 0,
};
const rawUsage = {
  input_tokens: 20,
  output_tokens: 7,
  input_tokens_details: { cached_tokens: 5 },
  output_tokens_details: { reasoning_tokens: 3 },
};
afterEach(() => {
  vi.unstubAllGlobals();
});
function config(
  protocol: ProviderConfig["protocol"] = "openai",
): ProviderConfig {
  return ProviderConfigSchema.parse({
    name: "opaque",
    model: "opaque",
    protocol,
    base_url: "https://example.invalid",
    api_key: "mock",
    price: {
      currency: "USD",
      input: 1,
      output: 2,
      cache_read: 0.1,
      cache_write: 1.2,
      source: "explicit fixture",
      effective_at: "2025-01-01T00:00:00Z",
    },
  });
}
function sse(events: Record<string, unknown>[]): Response {
  return new Response(
    events
      .map(
        (event) =>
          `event: ${String(event.type)}\ndata: ${JSON.stringify(event)}\n\n`,
      )
      .join(""),
    { headers: { "content-type": "text/event-stream" } },
  );
}
function completed(usage: unknown = rawUsage): Record<string, unknown> {
  return {
    type: "response.completed",
    sequence_number: 1,
    response: { id: "resp", status: "completed", usage },
  };
}
function conversation(): ConversationManager {
  const conv = new ConversationManager();
  conv.addUserMessage("test");
  return conv;
}
async function collect(
  stream: AsyncGenerator<StreamEvent>,
): Promise<StreamEvent[]> {
  const events: StreamEvent[] = [];
  for await (const event of stream) {
    events.push(event);
  }
  return events;
}
describe("provider usage and retries", () => {
  it.each(["anthropic", "openai", "openai-compat"] as const)(
    "records a %s normalized request",
    async (protocol) => {
      const events =
        protocol === "anthropic"
          ? [
              {
                type: "message_start",
                message: {
                  id: "msg",
                  type: "message",
                  role: "assistant",
                  model: "opaque",
                  content: [],
                  stop_reason: null,
                  stop_sequence: null,
                  usage: {
                    input_tokens: 15,
                    output_tokens: 0,
                    cache_read_input_tokens: 5,
                    cache_creation_input_tokens: 0,
                  },
                },
              },
              {
                type: "message_delta",
                delta: { stop_reason: "end_turn", stop_sequence: null },
                usage: { output_tokens: 7 },
              },
              { type: "message_stop" },
            ]
          : protocol === "openai"
            ? [completed()]
            : [
                {
                  type: "chunk",
                  choices: [{ index: 0, delta: {}, finish_reason: "stop" }],
                },
                {
                  type: "chunk",
                  choices: [],
                  usage: {
                    prompt_tokens: 20,
                    completion_tokens: 7,
                    prompt_tokens_details: { cached_tokens: 5 },
                    completion_tokens_details: { reasoning_tokens: 3 },
                  },
                },
              ];
      vi.stubGlobal(
        "fetch",
        vi.fn(() => Promise.resolve(sse(events))),
      );
      const client = await createClient(config(protocol), "system");
      const result = await collect(client.stream(conversation(), []));
      expect(result.at(-1)).toMatchObject({
        type: "stream_end",
        usage: normalized,
        usageComplete: true,
      });
      expect(vi.mocked(fetch)).toHaveBeenCalledTimes(1);
    },
  );
  it.each(["anthropic", "openai", "openai-compat"] as const)(
    "limits %s retries to the configured request count",
    async (protocol) => {
      const fetchMock = vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify({ error: { message: "retry" } }), {
            status: 503,
            headers: { "content-type": "application/json", "retry-after": "0" },
          }),
        ),
      );
      vi.stubGlobal("fetch", fetchMock);
      const client = await createClient(config(protocol), "system");
      await expect(
        collect(
          client.stream(conversation(), [], undefined, { maxRetries: 1 }),
        ),
      ).rejects.toBeInstanceOf(ServerError);
      expect(fetchMock).toHaveBeenCalledTimes(2);
    },
  );
  it("retries a pre-output failure and reports terminal usage once", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ error: { message: "retry" } }), {
          status: 503,
          headers: { "content-type": "application/json", "retry-after": "0" },
        }),
      )
      .mockResolvedValueOnce(sse([completed()]));
    vi.stubGlobal("fetch", fetchMock);
    const client = await createClient(config(), "system");
    const result = await collect(
      client.stream(conversation(), [], undefined, { maxRetries: 1 }),
    );
    expect(result.filter((event) => event.type === "stream_end")).toHaveLength(
      1,
    );
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
  it("saves failed response usage and never retries after partial usage", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(
          sse([
            {
              type: "response.in_progress",
              sequence_number: 0,
              response: { id: "resp", status: "in_progress", usage: rawUsage },
            },
            {
              type: "response.failed",
              sequence_number: 1,
              response: {
                status: "failed",
                usage: rawUsage,
                error: { code: "server_error", message: "failed" },
              },
            },
          ]),
        ),
      ),
    );
    const stream = new OpenAIClient(config(), "system").stream(
      conversation(),
      [],
      undefined,
      { maxRetries: 3 },
    );
    await expect(stream.next()).resolves.toMatchObject({
      value: { type: "usage_snapshot", usage: normalized },
    });
    await expect(collect(stream)).rejects.toThrow("failed");
    expect(fetch).toHaveBeenCalledTimes(1);
  });
  it("marks absent terminal usage as incomplete", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.resolve(sse([completed(null)]))),
    );
    const events = await collect(
      new OpenAIClient(config(), "system").stream(conversation(), []),
    );
    expect(events).toEqual([
      expect.objectContaining({ type: "stream_end", usageComplete: false }),
    ]);
  });
  it("retains Anthropic partial usage when the consumer returns", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(
          sse([
            {
              type: "message_start",
              message: {
                id: "msg",
                type: "message",
                role: "assistant",
                model: "opaque",
                content: [],
                stop_reason: null,
                stop_sequence: null,
                usage: {
                  input_tokens: 15,
                  output_tokens: 0,
                  cache_read_input_tokens: 5,
                  cache_creation_input_tokens: 3,
                  cache_creation: {
                    ephemeral_5m_input_tokens: 1,
                    ephemeral_1h_input_tokens: 2,
                  },
                },
              },
            },
            {
              type: "content_block_start",
              index: 0,
              content_block: { type: "text", text: "" },
            },
            {
              type: "content_block_delta",
              index: 0,
              delta: { type: "text_delta", text: "partial" },
            },
          ]),
        ),
      ),
    );
    const stream = new AnthropicClient(config("anthropic"), "system").stream(
      conversation(),
      [],
    );
    expect((await stream.next()).value).toMatchObject({
      type: "usage_snapshot",
      usage: { inputTokens: 15, cacheCreationByTTL: { "300": 1, "3600": 2 } },
    });
    expect((await stream.next()).value).toEqual({
      type: "text_delta",
      text: "partial",
    });
    await stream.return(undefined);
  });
  it("does not start a request for an already aborted signal", async () => {
    const abort = new AbortController();
    abort.abort();
    vi.stubGlobal("fetch", vi.fn());
    await expect(
      collect(
        new OpenAICompatClient(config("openai-compat"), "system").stream(
          conversation(),
          [],
          abort.signal,
        ),
      ),
    ).rejects.toThrow();
    expect(fetch).not.toHaveBeenCalled();
  });
});
