import { extname } from "node:path";
import { Worker } from "node:worker_threads";

import {
  IMAGE_PROCESSING_ABORTED_ERROR,
  IMAGE_WORKER_EXIT_ERROR,
  IMAGE_WORKER_TIMEOUT_ERROR,
  IMAGE_WORKER_TIMEOUT_MS,
  MAX_DIMENSION_PX,
  MAX_IMAGE_PIXELS,
  MAX_IMAGE_BYTES_PASSTHROUGH,
} from "@/images/constants.js";
import { ImageWorkerResponseSchema } from "@/images/types.js";
import type {
  ImageProcessingRequest,
  ImageWorkerData,
  ProcessedImage,
} from "@/images/types.js";

let pending = Promise.resolve();
let retiring: Promise<unknown> = Promise.resolve();

function abortError(signal: AbortSignal): Error {
  const reason: unknown = signal.reason;
  return reason instanceof Error
    ? reason
    : new Error(IMAGE_PROCESSING_ABORTED_ERROR);
}

export function processImage(
  request: ImageProcessingRequest,
  signal?: AbortSignal,
): Promise<ProcessedImage> {
  const result = Promise.withResolvers<ProcessedImage>();
  const onAbort = (): void => {
    if (signal) {
      result.reject(abortError(signal));
    }
  };
  signal?.addEventListener("abort", onAbort, { once: true });
  if (signal?.aborted) {
    onAbort();
  }

  pending = pending
    .then(async () => {
      if (signal?.aborted) {
        return;
      }
      const deadline = performance.now() + IMAGE_WORKER_TIMEOUT_MS;
      const bytes = Uint8Array.from(request.bytes);
      const workerData: ImageWorkerData = {
        request: { ...request, bytes },
        deadline,
        maxDimension: MAX_DIMENSION_PX,
        maxPixels: MAX_IMAGE_PIXELS,
        maxBytes: MAX_IMAGE_BYTES_PASSTHROUGH,
      };
      const worker = new Worker(
        new URL(
          `./image-worker${extname(import.meta.filename)}`,
          import.meta.url,
        ),
        {
          workerData,
          transferList: [bytes.buffer],
          execArgv: [],
        },
      );

      const timeout = (): void => {
        result.reject(new Error(IMAGE_WORKER_TIMEOUT_ERROR));
      };
      const timer = setTimeout(
        timeout,
        Math.ceil(deadline - performance.now()),
      );
      worker.once("message", (message: unknown) => {
        if (performance.now() >= deadline) {
          timeout();
          return;
        }
        const response = ImageWorkerResponseSchema.safeParse(message);
        if (!response.success) {
          result.reject(response.error);
        } else if ("error" in response.data) {
          result.reject(new Error(response.data.error));
        } else {
          result.resolve(response.data.image);
        }
      });
      worker.once("error", result.reject);
      worker.once("exit", () => {
        result.reject(new Error(IMAGE_WORKER_EXIT_ERROR));
      });
      try {
        await result.promise;
      } finally {
        clearTimeout(timer);
        // Native work can outlive termination. Allow one retiring worker alongside the next job.
        const previous = retiring;
        retiring = worker.terminate().catch(() => undefined);
        await previous;
      }
    })
    .catch(result.reject);
  return result.promise.finally(() => {
    signal?.removeEventListener("abort", onAbort);
  });
}
