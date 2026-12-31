import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

import type { ProviderConfig } from "@/config/provider-config.js";
import { ConversationManager } from "@/conversation/index.js";
import { AnthropicClient } from "@/llm/anthropic.js";
import type { LLMClient } from "@/llm/client.js";
import {
  ContextTooLongError,
  LLMError,
  NetworkError,
  RateLimitError,
  ServerError,
} from "@/llm/errors.js";
import type { StreamEvent } from "@/llm/events.js";
import { OpenAIClient, OpenAICompatClient } from "@/llm/openai.js";

afterEach(() => {
  vi.unstubAllGlobals();
});

function config(protocol: ProviderConfig["protocol"]): ProviderConfig {
  return {
    name: "test",
    protocol,
    base_url: "https://example.invalid",
    api_key: "test",
    model: "test",
  };
}

function mockStream(events: { type: string; [key: string]: unknown }[]): void {
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      Promise.resolve(
        new Response(
          events
            .map(
              (event) =>
                `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`,
            )
            .join(""),
          { headers: { "content-type": "text/event-stream" } },
        ),
      ),
    ),
  );
}

async function collect(
  client: LLMClient,
  events: StreamEvent[] = [],
): Promise<StreamEvent[]> {
  const conversation = new ConversationManager();
  conversation.addUserMessage("hello");
  for await (const event of client.stream(conversation, [])) {
    events.push(event);
  }
  return events;
}

const usage = {
  input_tokens: 20,
  output_tokens: 7,
  total_tokens: 27,
  input_tokens_details: { cached_tokens: 5 },
  output_tokens_details: { reasoning_tokens: 0 },
};

describe("request-scoped system prompt", () => {
  it.each(["anthropic", "openai", "openai-compat"] as const)(
    "isolates a %s analysis request from the coding prompt",
    async (protocol) => {
      mockStream([]);
      const client =
        protocol === "anthropic"
          ? new AnthropicClient(config(protocol), "coding system")
          : protocol === "openai"
            ? new OpenAIClient(config(protocol), "coding system")
            : new OpenAICompatClient(config(protocol), "coding system");
      const conversation = new ConversationManager();
      conversation.addUserMessage("session evidence");
      for (const systemPrompt of ["feedback system", undefined]) {
        await expect(
          client.stream(conversation, [], undefined, { systemPrompt }).next(),
        ).rejects.toThrow();
      }
      const fetchMock = vi.mocked(fetch);
      expect(fetchMock).toHaveBeenCalledTimes(2);
      const payloads = fetchMock.mock.calls.map(([, options]) => {
        const payload: unknown = JSON.parse(z.string().parse(options?.body));
        return JSON.stringify(payload);
      });
      expect(payloads[0]).toContain("feedback system");
      expect(payloads[0]).not.toContain("coding system");
      expect(payloads[1]).toContain("coding system");
      expect(payloads[1]).not.toContain("feedback system");
    },
  );
});

describe("Responses terminal events", () => {
  it.each([
    { call_id: "", name: "NoArgs" },
    { call_id: "call_1", name: "" },
  ])("rejects a function call without a valid identity", async (item) => {
    mockStream([
      {
        type: "response.output_item.added",
        sequence_number: 0,
        output_index: 0,
        item: {
          type: "function_call",
          id: "fc_1",
          status: "in_progress",
          arguments: "",
          ...item,
        },
      },
    ]);
    const events: StreamEvent[] = [];

    await expect(
      collect(new OpenAIClient(config("openai"), "system"), events),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events.some((event) => event.type === "tool_call_start")).toBe(
      false,
    );
  });

  it("emits one reasoning block for multiple summary parts", async () => {
    const item = {
      type: "reasoning",
      id: "rs_1",
      status: "completed",
      summary: [],
    };
    mockStream([
      {
        type: "response.output_item.added",
        sequence_number: 0,
        output_index: 0,
        item: { ...item, status: "in_progress" },
      },
      {
        type: "response.reasoning_summary_text.delta",
        sequence_number: 1,
        output_index: 0,
        item_id: "rs_1",
        summary_index: 0,
        delta: "first ",
      },
      {
        type: "response.reasoning_summary_text.done",
        sequence_number: 2,
        output_index: 0,
        item_id: "rs_1",
        summary_index: 0,
        text: "first ",
      },
      {
        type: "response.reasoning_summary_text.delta",
        sequence_number: 3,
        output_index: 0,
        item_id: "rs_1",
        summary_index: 1,
        delta: "second",
      },
      {
        type: "response.reasoning_summary_text.done",
        sequence_number: 4,
        output_index: 0,
        item_id: "rs_1",
        summary_index: 1,
        text: "second",
      },
      {
        type: "response.output_item.done",
        sequence_number: 5,
        output_index: 0,
        item,
      },
      {
        type: "response.completed",
        sequence_number: 6,
        response: { id: "resp_test", status: "completed", usage },
      },
    ]);

    const events = await collect(new OpenAIClient(config("openai"), "system"));
    expect(
      events.filter((event) => event.type === "thinking_complete"),
    ).toEqual([
      {
        type: "thinking_complete",
        thinking: "first second",
        signature: "rs_1",
      },
    ]);
  });

  it("rejects a computer call without a valid lifecycle", async () => {
    mockStream([
      {
        type: "response.output_item.done",
        sequence_number: 0,
        output_index: 0,
        item: {
          type: "computer_call",
          id: "item_1",
          call_id: "call_1",
          status: "completed",
          actions: [],
          pending_safety_checks: [],
        },
      },
    ]);
    const events: StreamEvent[] = [];

    await expect(
      collect(new OpenAIClient(config("openai"), "system"), events),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events.some((event) => event.type === "tool_call_complete")).toBe(
      false,
    );
  });

  it("marks malformed function-call JSON instead of treating it as empty arguments", async () => {
    const item = {
      type: "function_call",
      id: "fc_1",
      call_id: "call_1",
      name: "NoArgs",
      arguments: '{"broken":',
      status: "completed",
    };
    mockStream([
      {
        type: "response.output_item.added",
        sequence_number: 0,
        output_index: 0,
        item: { ...item, arguments: "", status: "in_progress" },
      },
      {
        type: "response.function_call_arguments.delta",
        sequence_number: 1,
        output_index: 0,
        item_id: "fc_1",
        delta: '{"broken":',
      },
      {
        type: "response.output_item.done",
        sequence_number: 2,
        output_index: 0,
        item,
      },
      {
        type: "response.completed",
        sequence_number: 3,
        response: { id: "resp_test", status: "completed", usage },
      },
    ]);

    const events = await collect(new OpenAIClient(config("openai"), "system"));
    const complete = events.find(
      (event) =>
        event.type === "tool_call_complete" && event.toolId === "call_1",
    );
    expect(complete).toMatchObject({
      type: "tool_call_complete",
      toolName: "NoArgs",
      toolId: "call_1",
      arguments: {},
    });
    expect(
      complete?.type === "tool_call_complete" ? complete.parseError : "",
    ).toContain("Invalid tool arguments JSON");
  });

  it("emits native computer calls as ComputerUse invocations", async () => {
    const item = {
      type: "computer_call",
      id: "item_1",
      call_id: "call_1",
      status: "in_progress",
      actions: [
        { type: "move", x: 10, y: 20, keys: null },
        {
          type: "scroll",
          x: 10,
          y: 20,
          scroll_x: 30,
          scroll_y: -40,
          keys: ["SHIFT"],
        },
      ],
      pending_safety_checks: [
        { id: "check_1", code: "navigation", message: "Review navigation" },
      ],
    };
    mockStream([
      {
        type: "response.output_item.added",
        sequence_number: 0,
        output_index: 0,
        item,
      },
      {
        type: "response.output_item.done",
        sequence_number: 1,
        output_index: 0,
        item,
      },
      {
        type: "response.completed",
        sequence_number: 2,
        response: { id: "resp_test", status: "completed", usage },
      },
    ]);

    const events = await collect(new OpenAIClient(config("openai"), "system"));
    expect(events[0]).toEqual({
      type: "tool_call_start",
      toolName: "ComputerUse",
      toolId: "call_1",
    });
    expect(events[1]).toEqual({
      type: "tool_call_complete",
      toolName: "ComputerUse",
      toolId: "call_1",
      providerItemId: "item_1",
      arguments: {
        actions: [
          { type: "move", x: 10, y: 20 },
          {
            type: "scroll",
            x: 10,
            y: 20,
            scrollX: 30,
            scrollY: -40,
            keys: ["SHIFT"],
          },
        ],
        pendingSafetyChecks: [
          { id: "check_1", code: "navigation", message: "Review navigation" },
        ],
        status: "in_progress",
      },
    });
  });

  it.each(["response.completed", "response.incomplete"])(
    "finalizes %s with usage",
    async (type) => {
      mockStream([
        {
          type,
          sequence_number: 0,
          response: {
            id: "resp_test",
            status: type === "response.completed" ? "completed" : "incomplete",
            incomplete_details:
              type === "response.incomplete"
                ? { reason: "max_output_tokens" }
                : null,
            usage,
          },
        },
      ]);
      const events = await collect(
        new OpenAIClient(config("openai"), "system"),
      );
      expect(events.filter((event) => event.type !== "usage_snapshot")).toEqual(
        [
          {
            type: "stream_end",
            usageComplete: true,
            stopReason:
              type === "response.completed" ? "end_turn" : "max_tokens",
            usage: {
              inputTokens: 15,
              outputTokens: 7,
              cacheReadInputTokens: 5,
              cacheCreationInputTokens: 0,
            },
          },
        ],
      );
    },
  );

  it("defaults absent cache details to zero", async () => {
    mockStream([
      {
        type: "response.completed",
        sequence_number: 0,
        response: {
          id: "resp_test",
          status: "completed",
          usage: { input_tokens: 20, output_tokens: 7 },
        },
      },
    ]);
    const events = await collect(new OpenAIClient(config("openai"), "system"));
    expect(events[0]).toMatchObject({
      usage: { inputTokens: 20, cacheReadInputTokens: 0 },
    });
  });

  it("reports content filtering instead of a successful end or token retry", async () => {
    mockStream([
      {
        type: "response.incomplete",
        sequence_number: 0,
        response: {
          status: "incomplete",
          incomplete_details: { reason: "content_filter" },
        },
      },
    ]);
    const events: StreamEvent[] = [];
    await expect(
      collect(new OpenAIClient(config("openai"), "system"), events),
    ).rejects.toThrow("content_filter");
    expect(events).toEqual([]);
  });

  it.each(["server_error", "context_length_exceeded"])(
    "surfaces failed response code %s",
    async (code) => {
      mockStream([
        {
          type: "response.failed",
          sequence_number: 0,
          response: {
            status: "failed",
            error: { code, message: "provider failure" },
          },
        },
      ]);
      await expect(
        collect(new OpenAIClient(config("openai"), "system")),
      ).rejects.toBeInstanceOf(
        code === "context_length_exceeded" ? ContextTooLongError : LLMError,
      );
    },
  );

  it("surfaces an error event", async () => {
    mockStream([
      {
        type: "error",
        code: "server_error",
        message: "stream failed",
        param: null,
        sequence_number: 0,
      },
    ]);
    await expect(
      collect(new OpenAIClient(config("openai"), "system")),
    ).rejects.toThrow("stream failed");
  });

  it("rejects an EOF after partial output", async () => {
    mockStream([
      {
        type: "response.output_text.delta",
        delta: "partial",
        sequence_number: 0,
      },
    ]);
    const events: StreamEvent[] = [];
    await expect(
      collect(new OpenAIClient(config("openai"), "system"), events),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events).toEqual([{ type: "text_delta", text: "partial" }]);
  });
});

describe("Chat Completions terminal boundaries", () => {
  it("rejects unknown finish reasons even after complete tool deltas", async () => {
    mockStream([
      {
        type: "chunk",
        choices: [
          {
            index: 0,
            delta: {
              tool_calls: [
                {
                  index: 0,
                  id: "call-1",
                  type: "function",
                  function: { name: "ReadFile", arguments: "{}" },
                },
              ],
            },
            finish_reason: null,
          },
        ],
      },
      {
        type: "chunk",
        choices: [
          { index: 0, delta: {}, finish_reason: "unknown_gateway_reason" },
        ],
      },
    ]);
    const events: StreamEvent[] = [];
    await expect(
      collect(
        new OpenAICompatClient(config("openai-compat"), "system"),
        events,
      ),
    ).rejects.toBeInstanceOf(LLMError);
    expect(events.some((event) => event.type === "stream_end")).toBe(false);
  });
  it("rejects EOF without a finish reason", async () => {
    mockStream([
      {
        type: "chunk",
        choices: [
          { index: 0, delta: { content: "partial" }, finish_reason: null },
        ],
      },
    ]);
    const events: StreamEvent[] = [];
    await expect(
      collect(
        new OpenAICompatClient(config("openai-compat"), "system"),
        events,
      ),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events).toEqual([{ type: "text_delta", text: "partial" }]);
  });

  it("emits tool_call_complete with empty args when the server sends none", async () => {
    // Some compat servers return "" (or omit the field entirely) instead of
    // "{}" for no-argument tool calls; the call must still complete instead
    // of being silently dropped.
    mockStream([
      {
        type: "chunk",
        choices: [
          {
            index: 0,
            delta: {
              tool_calls: [
                {
                  index: 0,
                  id: "call_1",
                  function: { name: "TodoWrite", arguments: "" },
                },
              ],
            },
            finish_reason: null,
          },
        ],
      },
      {
        type: "chunk",
        choices: [{ index: 0, delta: {}, finish_reason: "tool_calls" }],
      },
    ]);
    const events = await collect(
      new OpenAICompatClient(config("openai-compat"), "system"),
    );
    expect(events).toContainEqual({
      type: "tool_call_start",
      toolName: "TodoWrite",
      toolId: "call_1",
    });
    expect(events).toContainEqual({
      type: "tool_call_complete",
      toolName: "TodoWrite",
      toolId: "call_1",
      arguments: {},
    });
  });

  it("marks malformed tool JSON and preserves the call pairing", async () => {
    mockStream([
      {
        type: "chunk",
        choices: [
          {
            index: 0,
            delta: {
              tool_calls: [
                {
                  index: 0,
                  id: "call_bad",
                  function: { name: "NoArgs", arguments: '{"broken":' },
                },
              ],
            },
            finish_reason: null,
          },
        ],
      },
      {
        type: "chunk",
        choices: [{ index: 0, delta: {}, finish_reason: "tool_calls" }],
      },
    ]);

    const events = await collect(
      new OpenAICompatClient(config("openai-compat"), "system"),
    );
    const complete = events.find(
      (event) =>
        event.type === "tool_call_complete" && event.toolId === "call_bad",
    );
    expect(complete).toMatchObject({
      type: "tool_call_complete",
      toolName: "NoArgs",
      toolId: "call_bad",
      arguments: {},
    });
    expect(
      complete?.type === "tool_call_complete" ? complete.parseError : "",
    ).toContain("Invalid tool arguments JSON");
  });

  it.each([
    { id: undefined, name: "NoArgs", missing: "id" },
    { id: "call_1", name: undefined, missing: "name" },
  ])(
    "rejects a tool call missing $missing without emitting completion",
    async ({ id, name }) => {
      mockStream([
        {
          type: "chunk",
          choices: [
            {
              index: 0,
              delta: {
                tool_calls: [
                  {
                    index: 0,
                    ...(id ? { id } : {}),
                    function: {
                      ...(name ? { name } : {}),
                      arguments: "{}",
                    },
                  },
                ],
              },
              finish_reason: null,
            },
          ],
        },
        {
          type: "chunk",
          choices: [{ index: 0, delta: {}, finish_reason: "tool_calls" }],
        },
      ]);
      const events: StreamEvent[] = [];

      await expect(
        collect(
          new OpenAICompatClient(config("openai-compat"), "system"),
          events,
        ),
      ).rejects.toBeInstanceOf(NetworkError);
      expect(events.some((event) => event.type === "tool_call_complete")).toBe(
        false,
      );
    },
  );

  it("retains a trailing usage-only chunk after the finish reason", async () => {
    mockStream([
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
        },
      },
    ]);
    const events = await collect(
      new OpenAICompatClient(config("openai-compat"), "system"),
    );
    expect(events.filter((event) => event.type !== "usage_snapshot")).toEqual([
      {
        type: "stream_end",
        usageComplete: true,
        stopReason: "end_turn",
        usage: {
          inputTokens: 15,
          outputTokens: 7,
          cacheReadInputTokens: 5,
          cacheCreationInputTokens: 0,
        },
      },
    ]);
  });
});

describe("Anthropic thinking replay", () => {
  it.each([
    { id: "", name: "NoArgs" },
    { id: "tool_1", name: "" },
  ])("rejects a tool call without a valid identity", async (contentBlock) => {
    mockStream([
      {
        type: "message_start",
        message: {
          id: "msg_test",
          type: "message",
          role: "assistant",
          model: "test",
          content: [],
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 1, output_tokens: 0 },
        },
      },
      {
        type: "content_block_start",
        index: 0,
        content_block: { type: "tool_use", input: {}, ...contentBlock },
      },
    ]);
    const events: StreamEvent[] = [];

    await expect(
      collect(new AnthropicClient(config("anthropic"), "system"), events),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events.some((event) => event.type === "tool_call_start")).toBe(
      false,
    );
  });

  it("rejects a truncated stream without message_stop", async () => {
    mockStream([
      {
        type: "message_start",
        message: {
          id: "msg_test",
          type: "message",
          role: "assistant",
          model: "test",
          content: [],
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 1, output_tokens: 0 },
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
      { type: "content_block_stop", index: 0 },
      {
        type: "message_delta",
        delta: { stop_reason: "end_turn", stop_sequence: null },
        usage: { output_tokens: 1 },
      },
    ]);
    const events: StreamEvent[] = [];

    await expect(
      collect(new AnthropicClient(config("anthropic"), "system"), events),
    ).rejects.toBeInstanceOf(NetworkError);
    expect(events).toContainEqual({ type: "text_delta", text: "partial" });
    expect(events.some((event) => event.type === "stream_end")).toBe(false);
  });

  it("marks malformed tool JSON instead of treating it as empty arguments", async () => {
    mockStream([
      {
        type: "message_start",
        message: {
          id: "msg_test",
          type: "message",
          role: "assistant",
          model: "test",
          content: [],
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 1, output_tokens: 0 },
        },
      },
      {
        type: "content_block_start",
        index: 0,
        content_block: {
          type: "tool_use",
          id: "tool_bad",
          name: "NoArgs",
          input: {},
        },
      },
      {
        type: "content_block_delta",
        index: 0,
        delta: { type: "input_json_delta", partial_json: '{"broken":' },
      },
      { type: "content_block_stop", index: 0 },
      {
        type: "message_delta",
        delta: { stop_reason: "tool_use", stop_sequence: null },
        usage: { output_tokens: 1 },
      },
      { type: "message_stop" },
    ]);

    const events = await collect(
      new AnthropicClient(config("anthropic"), "system"),
    );
    const complete = events.find(
      (event) =>
        event.type === "tool_call_complete" && event.toolId === "tool_bad",
    );
    expect(complete).toMatchObject({
      type: "tool_call_complete",
      toolName: "NoArgs",
      toolId: "tool_bad",
      arguments: {},
    });
    expect(
      complete?.type === "tool_call_complete" ? complete.parseError : "",
    ).toContain("Invalid tool arguments JSON");
  });

  it("maps the native computer tool name to ComputerUse", async () => {
    mockStream([
      {
        type: "message_start",
        message: {
          id: "msg_test",
          type: "message",
          role: "assistant",
          model: "test",
          content: [],
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 1, output_tokens: 0 },
        },
      },
      {
        type: "content_block_start",
        index: 0,
        content_block: {
          type: "tool_use",
          id: "tool_1",
          name: "computer",
          input: {},
        },
      },
      {
        type: "content_block_delta",
        index: 0,
        delta: {
          type: "input_json_delta",
          partial_json: '{"action":"screenshot"}',
        },
      },
      { type: "content_block_stop", index: 0 },
      {
        type: "message_delta",
        delta: { stop_reason: "tool_use", stop_sequence: null },
        usage: { output_tokens: 1 },
      },
      { type: "message_stop" },
    ]);

    const events = await collect(
      new AnthropicClient(config("anthropic"), "system"),
    );
    expect(events).toContainEqual({
      type: "tool_call_start",
      toolName: "ComputerUse",
      toolId: "tool_1",
    });
    expect(events).toContainEqual({
      type: "tool_call_complete",
      toolName: "ComputerUse",
      toolId: "tool_1",
      arguments: { action: "screenshot" },
    });
  });

  it("assembles every signature fragment before emitting thinking_complete", async () => {
    mockStream([
      {
        type: "message_start",
        message: {
          id: "msg_test",
          type: "message",
          role: "assistant",
          model: "test",
          content: [],
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 1, output_tokens: 0 },
        },
      },
      {
        type: "content_block_start",
        index: 0,
        content_block: { type: "thinking", thinking: "", signature: "" },
      },
      {
        type: "content_block_delta",
        index: 0,
        delta: { type: "thinking_delta", thinking: "thought" },
      },
      {
        type: "content_block_delta",
        index: 0,
        delta: { type: "signature_delta", signature: "first" },
      },
      {
        type: "content_block_delta",
        index: 0,
        delta: { type: "signature_delta", signature: "second" },
      },
      { type: "content_block_stop", index: 0 },
      {
        type: "message_delta",
        delta: { stop_reason: "end_turn", stop_sequence: null },
        usage: { output_tokens: 1 },
      },
      { type: "message_stop" },
    ]);
    const events = await collect(
      new AnthropicClient(config("anthropic"), "system"),
    );
    expect(events.find((event) => event.type === "thinking_complete")).toEqual({
      type: "thinking_complete",
      thinking: "thought",
      signature: "firstsecond",
    });
  });
});

describe("provider rate-limit headers", () => {
  it.each(["anthropic", "openai", "openai-compat"] as const)(
    "classifies transient HTTP errors and retains Retry-After for %s",
    async (protocol) => {
      for (const status of [408, 503]) {
        vi.stubGlobal(
          "fetch",
          vi.fn(() =>
            Promise.resolve(
              new Response(
                JSON.stringify({
                  error: { type: "api_error", message: "try again" },
                }),
                {
                  status,
                  headers: {
                    "content-type": "application/json",
                    "retry-after": "7",
                    "x-should-retry": "false",
                  },
                },
              ),
            ),
          ),
        );
        const client =
          protocol === "anthropic"
            ? new AnthropicClient(config(protocol), "system")
            : protocol === "openai"
              ? new OpenAIClient(config(protocol), "system")
              : new OpenAICompatClient(config(protocol), "system");
        await expect(collect(client)).rejects.toMatchObject({
          name: ServerError.name,
          retryAfter: "7",
        });
      }
    },
  );

  it.each(["anthropic", "openai", "openai-compat"] as const)(
    "preserves Retry-After for %s",
    async (protocol) => {
      vi.stubGlobal(
        "fetch",
        vi.fn(() =>
          Promise.resolve(
            new Response(
              JSON.stringify({
                error: { type: "rate_limit_error", message: "slow down" },
              }),
              {
                status: 429,
                headers: {
                  "content-type": "application/json",
                  "retry-after": "12",
                  "x-should-retry": "false",
                },
              },
            ),
          ),
        ),
      );
      const client =
        protocol === "anthropic"
          ? new AnthropicClient(config(protocol), "system")
          : protocol === "openai"
            ? new OpenAIClient(config(protocol), "system")
            : new OpenAICompatClient(config(protocol), "system");
      await expect(collect(client)).rejects.toMatchObject({
        name: RateLimitError.name,
        retryAfter: "12",
      });
    },
  );
});

describe("anthropic context-too-long classification", () => {
  function mockErrorResponse(status: number, body: object): void {
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify(body), {
            status,
            headers: {
              "content-type": "application/json",
              "x-should-retry": "false",
            },
          }),
        ),
      ),
    );
  }

  function anthropicError(message: string, type = "invalid_request_error") {
    return { type: "error", error: { type, message } };
  }

  it("classifies the Anthropic prompt-too-long 400 as ContextTooLongError", async () => {
    // Real Anthropic shape: context overflow is a 400 invalid_request_error,
    // not a 413.
    mockErrorResponse(
      400,
      anthropicError(
        "messages.0.content.0: prompt is too long: 209807 tokens > 200000 maximum",
      ),
    );
    await expect(
      collect(new AnthropicClient(config("anthropic"), "system")),
    ).rejects.toBeInstanceOf(ContextTooLongError);
  });

  it("classifies Anthropic-compatible gateway wording as ContextTooLongError", async () => {
    // Observed verbatim from DeepSeek's Anthropic-protocol endpoint
    // (api.deepseek.com/anthropic): OpenAI-style "maximum context length"
    // wording inside a 400 invalid_request_error.
    mockErrorResponse(
      400,
      anthropicError(
        "This model's maximum context length is 1048576 tokens. However, you requested 1300051 tokens (1300035 in the messages, 16 in the completion). Please reduce the length of the messages or completion.",
      ),
    );
    await expect(
      collect(new AnthropicClient(config("anthropic"), "system")),
    ).rejects.toBeInstanceOf(ContextTooLongError);
  });

  it("still classifies 413 as ContextTooLongError", async () => {
    mockErrorResponse(
      413,
      anthropicError("Request body exceeds maximum size", "request_too_large"),
    );
    await expect(
      collect(new AnthropicClient(config("anthropic"), "system")),
    ).rejects.toBeInstanceOf(ContextTooLongError);
  });

  it("leaves unrelated 400s as plain LLMError", async () => {
    mockErrorResponse(
      400,
      anthropicError(
        'messages: roles must alternate between "user" and "assistant"',
      ),
    );
    const err = await collect(
      new AnthropicClient(config("anthropic"), "system"),
    ).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(LLMError);
    expect(err).not.toBeInstanceOf(ContextTooLongError);
  });
});
