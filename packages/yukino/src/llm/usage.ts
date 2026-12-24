import { z } from "zod";

const tokenCount = z.number().int().nonnegative();

export const UsageSnapshotSchema = z.strictObject({
  inputTokens: tokenCount.optional(),
  outputTokens: tokenCount.optional(),
  cacheReadInputTokens: tokenCount.optional(),
  cacheCreationInputTokens: tokenCount.optional(),
  cacheCreationByTTL: z
    .record(z.string(), z.number().int().nonnegative())
    .optional(),
  reasoningTokens: tokenCount.optional(),
});
