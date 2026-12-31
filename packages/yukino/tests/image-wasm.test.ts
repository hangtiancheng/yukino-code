import { readFileSync } from "node:fs";
import type * as workerThreads from "node:worker_threads";

import { expect, it, vi } from "vitest";

import {
  MAX_IMAGE_BYTES_PASSTHROUGH,
  processImage,
  processScreenshot,
  sniffMediaType,
} from "@/images/index.js";
import { mcpContentToToolOutput } from "@/mcp/client.js";

let missing = false;

vi.mock("node:worker_threads", async (importOriginal) => {
  const threads = await importOriginal<typeof workerThreads>();
  return {
    ...threads,
    Worker: class extends threads.Worker {
      constructor(url: URL, options: workerThreads.WorkerOptions) {
        const fixture = new URL("./fixtures/image-wasm.ts", import.meta.url);
        if (missing) {
          fixture.searchParams.set("missing", "1");
        }
        super(url, {
          ...options,
          execArgv: ["--no-addons", "--import", fixture.href],
        });
      }
    },
  };
});

const gif = Buffer.from(
  "R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==",
  "base64",
);

it("converts a large MCP image with only the host's WASM binding", async () => {
  const frame = readFileSync(
    new URL(
      "../../../apps/yukino/images/testdata/animated.webp",
      import.meta.url,
    ),
  );
  const data = Buffer.concat([
    frame,
    Buffer.alloc(MAX_IMAGE_BYTES_PASSTHROUGH),
  ]).toString("base64");
  const result = await mcpContentToToolOutput([
    { type: "text", text: "caption" },
    { type: "image", mimeType: "image/webp", data },
  ]);
  expect(result.output).toBe("caption\n[Image: image/jpeg]");
  expect(result.contentBlocks).toMatchObject([
    { type: "text", text: "caption" },
    { type: "image", source: { media_type: "image/jpeg" } },
  ]);
});

it("crops screenshots with WASM and keeps the logical screen dimensions", async () => {
  const bytes = readFileSync(new URL("./fixtures/test.png", import.meta.url));
  const result = await processScreenshot(bytes, {
    screenWidth: 800,
    screenHeight: 600,
    maxWidth: 400,
    maxHeight: 300,
    coordinateScaleX: 2,
    coordinateScaleY: 2,
    region: [50, 60, 250, 210],
  });
  expect(result).toMatchObject({
    mediaType: "image/png",
    width: 640,
    height: 400,
    screenWidth: 800,
    screenHeight: 600,
  });
  expect(await sniffMediaType(Buffer.from(result.data, "base64"))).toBe(
    "image/png",
  );
});

it("isolates a failed binding load and runs the next job with WASM", async () => {
  missing = true;
  try {
    await expect(processImage({ bytes: gif })).rejects.toThrow(
      "WASM binding unavailable",
    );
  } finally {
    missing = false;
  }
  await expect(processImage({ bytes: gif })).resolves.toMatchObject({
    width: 1,
    height: 1,
    mediaType: "image/png",
  });
});
