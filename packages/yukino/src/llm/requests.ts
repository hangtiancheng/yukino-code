import { setTimeout } from "node:timers/promises";

import type { LLMStreamOptions } from "@/llm/client.js";
import {
  DEFAULT_REQUEST_RETRIES,
  MAX_REQUEST_RETRIES,
  MAX_REQUEST_RETRY_DELAY_MS,
  REQUEST_RETRY_DELAY_MS,
} from "@/llm/constants.js";
import { NetworkError, RateLimitError, ServerError } from "@/llm/errors.js";
import type { StreamEvent } from "@/llm/events.js";
import { retryAfterDelay } from "@/llm/retry.js";

export async function* streamWithRetries(
  factory: (start: () => void) => AsyncGenerator<StreamEvent>,
  signal?: AbortSignal,
  options?: LLMStreamOptions,
): AsyncGenerator<StreamEvent> {
  const requestedRetries = options?.maxRetries ?? DEFAULT_REQUEST_RETRIES;
  const retries = options?.warming
    ? 0
    : Math.min(
        MAX_REQUEST_RETRIES,
        Math.max(
          0,
          Math.floor(
            Number.isFinite(requestedRetries)
              ? requestedRetries
              : DEFAULT_REQUEST_RETRIES,
          ),
        ),
      );

  for (let index = 0; index <= retries; index++) {
    signal?.throwIfAborted();
    let started = false;
    let delivered = false;
    let retryError: unknown;
    try {
      for await (const event of factory(() => {
        started = true;
      })) {
        delivered = true;
        yield event;
      }
      return;
    } catch (error) {
      if (
        index >= retries ||
        !started ||
        delivered ||
        signal?.aborted ||
        !(
          error instanceof RateLimitError ||
          error instanceof ServerError ||
          error instanceof NetworkError
        )
      ) {
        throw error;
      }
      retryError = error;
    }
    const retryAfter =
      retryError instanceof RateLimitError || retryError instanceof ServerError
        ? retryError.retryAfter
        : undefined;
    await setTimeout(
      retryAfterDelay(
        retryAfter,
        REQUEST_RETRY_DELAY_MS * 2 ** index,
        MAX_REQUEST_RETRY_DELAY_MS,
      ),
      undefined,
      { signal },
    );
  }
}
