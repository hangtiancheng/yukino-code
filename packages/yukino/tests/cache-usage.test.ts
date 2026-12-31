import { describe, expect, it } from "vitest";

import { normalizeAnthropicUsage, normalizeOpenAIUsage } from "@/llm/events.js";

describe("normalized usage", () => {
  it("normalizes all three protocols without double-counting cache or reasoning", () => {
    expect(
      normalizeAnthropicUsage(
        {
          input_tokens: 10,
          output_tokens: 5,
          cache_read_input_tokens: 20,
          cache_creation_input_tokens: 30,
          cache_creation: {
            ephemeral_5m_input_tokens: 10,
            ephemeral_1h_input_tokens: 20,
          },
        },
        true,
      ),
    ).toEqual({
      inputTokens: 10,
      outputTokens: 5,
      cacheReadInputTokens: 20,
      cacheCreationInputTokens: 30,
      cacheCreationByTTL: { "300": 10, "3600": 20 },
    });
    for (const normalized of [
      normalizeOpenAIUsage({
        input_tokens: 30,
        output_tokens: 5,
        input_tokens_details: { cached_tokens: 20 },
        output_tokens_details: { reasoning_tokens: 4 },
      }),
      normalizeOpenAIUsage({
        prompt_tokens: 30,
        completion_tokens: 5,
        prompt_tokens_details: { cached_tokens: 20 },
        completion_tokens_details: { reasoning_tokens: 4 },
      }),
    ]) {
      expect(normalized).toEqual({
        inputTokens: 10,
        outputTokens: 5,
        cacheReadInputTokens: 20,
        cacheCreationInputTokens: 0,
        reasoningTokens: 4,
      });
    }
  });
});
