import { readFileSync } from "node:fs";

import sharp from "sharp";
import { describe, it, expect } from "vitest";

import { MAX_IMAGE_BYTES_PASSTHROUGH } from "@/images/constants.js";
import {
  expandMcpServerConfigEnvironment,
  mcpContentToToolOutput,
} from "@/mcp/client.js";
import { isRecord } from "@/utils/record.js";

// Small buffers pass through without decoding.
const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const DATA = Buffer.concat([PNG_MAGIC, Buffer.from("mcp-image")]).toString(
  "base64",
);

describe("mcpContentToToolOutput", () => {
  it("keeps text-only content as a plain string fallback", async () => {
    const result = await mcpContentToToolOutput([
      { type: "text", text: "hello" },
      { type: "text", text: "world" },
    ]);
    expect(result).toEqual({ output: "hello\nworld" });
  });

  it("preserves text and image order in Anthropic content blocks", async () => {
    const result = await mcpContentToToolOutput([
      { type: "text", text: "screenshot below" },
      { type: "image", data: DATA, mimeType: "image/png" },
    ]);
    expect(result.output).toBe("screenshot below\n[Image: image/png]");
    expect(result.output).not.toContain(DATA);
    expect(result.contentBlocks?.[0]).toEqual({
      type: "text",
      text: "screenshot below",
    });
    expect(result.contentBlocks?.[1]?.type).toBe("image");
    const source = isRecord(result.contentBlocks?.[1])
      ? result.contentBlocks[1].source
      : null;
    expect(isRecord(source) ? source.media_type : null).toBe("image/png");
    expect(isRecord(source) ? source.data : null).toBe(DATA);
  });

  it("keeps an image-only fallback separate from its rich block", async () => {
    const result = await mcpContentToToolOutput([
      { type: "image", data: DATA, mimeType: "image/png" },
    ]);
    expect(result.output).toBe("[Image: image/png]");
    expect(result.contentBlocks).toHaveLength(1);
    expect(result.contentBlocks?.[0]?.type).toBe("image");
  });

  it("reports the converted MIME type and keeps text when a second image cannot be decoded", async () => {
    const gif = await sharp({
      create: { width: 3, height: 2, channels: 3, background: "red" },
    })
      .gif()
      .toBuffer();
    const padding = Buffer.alloc(MAX_IMAGE_BYTES_PASSTHROUGH + 1);
    const result = await mcpContentToToolOutput([
      {
        type: "image",
        mimeType: "image/gif",
        data: Buffer.concat([gif, padding]).toString("base64"),
      },
      { type: "text", text: "caption" },
      {
        type: "image",
        mimeType: "image/png",
        data: padding.toString("base64"),
      },
    ]);
    const note =
      "[note: an image returned by the tool was too large and was dropped]";
    expect(result.output).toBe(`[Image: image/png]\ncaption\n${note}`);
    expect(result.contentBlocks).toMatchObject([
      { type: "image", source: { media_type: "image/png" } },
      { type: "text", text: "caption" },
      { type: "text", text: note },
    ]);
  });

  it("converts the first animated WebP frame and propagates cancellation", async () => {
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
    const content = [{ type: "image", mimeType: "image/webp", data }];
    const result = await mcpContentToToolOutput(content);
    expect(result.output).toBe("[Image: image/jpeg]");
    expect(result.contentBlocks).toMatchObject([
      { type: "image", source: { media_type: "image/jpeg" } },
    ]);

    const controller = new AbortController();
    const reason = new Error("tool canceled");
    const conversion = mcpContentToToolOutput(content, controller.signal);
    controller.abort(reason);
    await expect(conversion).rejects.toBe(reason);
  });

  it("keeps unsupported mime types in the JSON text fallback", async () => {
    const result = await mcpContentToToolOutput([
      { type: "image", data: DATA, mimeType: "image/tiff" },
    ]);
    expect(result.contentBlocks).toBeUndefined();
    expect(result.output).toBe("[Unsupported image: image/tiff]");
    expect(result.output).not.toContain(DATA);
  });
});

describe("expandMcpServerConfigEnvironment", () => {
  it("expands command, args, env, URL and headers without mutating the environment", () => {
    const environment = { BIN: "/opt/mcp", TOKEN: "secret" };
    const original = { ...environment };
    expect(
      expandMcpServerConfigEnvironment(
        {
          name: "server",
          command: "${BIN}/server",
          args: ["--token", "$TOKEN", "${MODE:-safe}"],
          env: { AUTH: "Bearer ${TOKEN}" },
        },
        environment,
      ),
    ).toEqual({
      name: "server",
      command: "/opt/mcp/server",
      args: ["--token", "secret", "safe"],
      env: { AUTH: "Bearer secret" },
    });
    expect(
      expandMcpServerConfigEnvironment(
        {
          name: "http",
          url: "https://${HOST:-example.com}/mcp",
          headers: { Authorization: "Bearer ${TOKEN}" },
        },
        environment,
      ),
    ).toEqual({
      name: "http",
      url: "https://example.com/mcp",
      headers: { Authorization: "Bearer secret" },
    });
    expect(environment).toEqual(original);
  });

  it("rejects an unset variable without a default", () => {
    expect(() =>
      expandMcpServerConfigEnvironment(
        { name: "server", command: "${MISSING}" },
        {},
      ),
    ).toThrow(/MISSING/);
  });
});
