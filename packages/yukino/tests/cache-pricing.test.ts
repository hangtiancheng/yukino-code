import { describe, expect, it } from "vitest";

import { estimateUsage, snapshotPrice } from "@/cache/pricing.js";
import {
  ProviderConfigSchema,
  type ProviderConfig,
} from "@/config/provider-config.js";
import type { UsageInfo } from "@/llm/events.js";
import { normalizeAnthropicUsage, normalizeOpenAIUsage } from "@/llm/events.js";

const now = Date.parse("2026-01-01T00:00:00Z");
function provider(): ProviderConfig {
  return ProviderConfigSchema.parse({
    name: "priced",
    protocol: "anthropic",
    base_url: "https://example.invalid",
    model: "opaque",
    price: {
      currency: "USD",
      source: "local declaration",
      effective_at: "2025-01-01T00:00:00Z",
      input: 2,
      output: 10,
      cache_read: 0.2,
      cache_write: 3,
      cache_creation_ttl: [
        { ttl_seconds: 300, rate: 3 },
        { ttl_seconds: 3600, rate: 4 },
      ],
      tiers: [
        {
          above_input_tokens: 100,
          input: 4,
          output: 20,
          cache_read: 0.4,
          cache_creation_ttl: [
            { ttl_seconds: 300, rate: 6 },
            { ttl_seconds: 3600, rate: 8 },
          ],
        },
      ],
    },
  });
}
const usage: UsageInfo = {
  inputTokens: 10,
  outputTokens: 5,
  cacheReadInputTokens: 20,
  cacheCreationInputTokens: 30,
  cacheCreationByTTL: { "300": 10, "3600": 20 },
  reasoningTokens: 4,
};
describe("explicit pricing and normalized usage", () => {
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
  it("uses whole-request context tiers and itemized TTL rates", () => {
    const price = snapshotPrice(provider(), now);
    expect(estimateUsage(usage, price).amount).toBeCloseTo(184 / 1_000_000);
    expect(
      estimateUsage({ ...usage, inputTokens: 60 }, price).amount,
    ).toBeCloseTo(568 / 1_000_000);
    expect(
      estimateUsage({ ...usage, cacheCreationByTTL: undefined }, price).amount,
    ).toBeNull();
    expect(
      estimateUsage({ ...usage, cacheCreationByTTL: { "999": 30 } }, price)
        .amount,
    ).toBeNull();
  });
  it("never guesses price, currency, missing usage, or expired prices", () => {
    const config = provider();
    expect(snapshotPrice({ ...config, price: undefined }, now)).toBeNull();
    expect(
      estimateUsage(usage, {
        ...config.price,
        currency: null,
        source: "unknown",
        effective_at: "2025-01-01T00:00:00Z",
      }),
    ).toEqual({ currency: null, amount: null });
    expect(
      estimateUsage({ inputTokens: 1 }, config.price ?? null).amount,
    ).toBeNull();
    expect(
      snapshotPrice(config, Date.parse("2024-01-01T00:00:00Z")),
    ).toBeNull();
    expect(
      snapshotPrice(
        {
          ...config,
          price: {
            ...config.price,
            currency: "USD",
            source: "expired",
            effective_at: "2025-01-01T00:00:00Z",
            effective_until: "2026-01-01T00:00:00Z",
          },
        },
        now,
      ),
    ).toBeNull();
    expect(
      ProviderConfigSchema.safeParse({
        ...config,
        price: { ...config.price, input: -1 },
      }).success,
    ).toBe(false);
  });
});
