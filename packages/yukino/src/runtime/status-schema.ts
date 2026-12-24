import { z } from "zod";

import { UsageSnapshotSchema } from "@/llm/usage.js";

const count = z.number().int().nonnegative();
export const RuntimeStatusSchema = z.strictObject({
  observedAt: count,
  sessionId: z.string(),
  model: z.string(),
  contextWindow: count,
  request: z
    .strictObject({
      runId: z.string(),
      sessionId: z.string(),
      model: z.string(),
      contextWindow: count,
      startedAt: count,
      observedAt: count,
      usage: UsageSnapshotSchema.nullable(),
      usageComplete: z.boolean(),
      inputTotalTokens: count.nullable(),
      cachePrefixTokens: count.nullable(),
      contextTokens: count.nullable(),
    })
    .nullable(),
  cache: z.strictObject({
    policy: z.strictObject({
      mode: z.enum(["off", "short", "long"]),
      reason: z.string().optional(),
      ttlSeconds: count.optional(),
      minTokens: count.optional(),
      mapping: z.enum(["anthropic_ephemeral", "openai_retention"]).optional(),
      bestEffort: z.literal(true),
    }),
    warmingMode: z.enum(["off", "streaming", "idle"]),
    warming: z.strictObject({
      state: z.enum([
        "off",
        "scheduled",
        "running",
        "idle",
        "paused",
        "disposed",
      ]),
      skipReason: z.string().optional(),
      decision: z
        .strictObject({
          allowed: z.boolean(),
          reason: z.string().optional(),
          currency: z
            .string()
            .regex(/^[A-Z]{3}$/u)
            .optional(),
          netBenefit: z.number().optional(),
          warmCost: z.number().nonnegative().optional(),
        })
        .optional(),
    }),
  }),
});

export type RuntimeStatus = z.infer<typeof RuntimeStatusSchema>;
