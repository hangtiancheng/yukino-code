import { randomBytes } from "node:crypto";
import type * as workerThreads from "node:worker_threads";

import sharp from "sharp";
import { expect, it, vi } from "vitest";

import {
  IMAGE_WORKER_TIMEOUT_ERROR,
  IMAGE_WORKER_TIMEOUT_MS,
} from "@/images/constants.js";
import { processImage } from "@/images/worker.js";

const started = Promise.withResolvers<undefined>();
const cleanup = Promise.withResolvers<undefined>();

vi.mock("node:worker_threads", async (importOriginal) => {
  const threads = await importOriginal<typeof workerThreads>();
  let first = true;
  return {
    ...threads,
    Worker: class extends threads.Worker {
      private readonly slow = first;

      constructor(url: URL, options: workerThreads.WorkerOptions) {
        if (first) {
          options.execArgv = [
            "--import",
            new URL("./fixtures/image-encode.ts", import.meta.url).href,
          ];
        }
        super(url, options);
        if (first) {
          first = false;
          const channel = new BroadcastChannel(`image-encode-${this.threadId}`);
          channel.onmessage = () => {
            started.resolve(undefined);
            channel.close();
          };
          this.once("exit", () => {
            channel.close();
          });
        }
      }

      override async terminate() {
        const exit = super.terminate();
        if (this.slow) {
          await cleanup.promise;
        }
        return exit;
      }
    },
  };
});

it("rejects during native PNG encoding and starts the next job before cleanup", async () => {
  const bytes = await sharp(randomBytes(1800 * 1800 * 3), {
    raw: { width: 1800, height: 1800, channels: 3 },
  })
    .png({ compressionLevel: 0 })
    .toBuffer();
  const small = Buffer.from(
    "R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==",
    "base64",
  );
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  try {
    const active = processImage({ bytes });
    const next = processImage({ bytes: small });
    await Promise.race([
      started.promise,
      active.then(() => {
        throw new Error("encode was not observed");
      }),
    ]);
    vi.advanceTimersByTime(IMAGE_WORKER_TIMEOUT_MS);
    await expect(active).rejects.toThrow(IMAGE_WORKER_TIMEOUT_ERROR);
    await expect(next).resolves.toMatchObject({ width: 1, height: 1 });
  } finally {
    cleanup.resolve(undefined);
    vi.useRealTimers();
  }
});
