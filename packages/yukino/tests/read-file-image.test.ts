import { mkdtempSync as createTempDir, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, it, expect } from "vitest";

import { FileStateCache } from "@/tools/file-state-cache.js";
import { ReadFileTool } from "@/tools/read-file.js";
import type { ToolContext, ToolResultContentBlock } from "@/tools/types.js";
import { WriteFileTool } from "@/tools/write-file.js";
import { isRecord } from "@/utils/record.js";

const PNG_MAGIC = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lRkAAAAASUVORK5CYII=",
  "base64",
);
const JPEG_MAGIC = Buffer.from([0xff, 0xd8, 0xff, 0xe0]);
const tempDirs = new Set<string>();

function mkdtempSync(prefix: string): string {
  const directory = createTempDir(prefix);
  tempDirs.add(directory);
  return directory;
}

afterEach(() => {
  for (const directory of tempDirs) {
    rmSync(directory, { recursive: true, force: true });
  }
  tempDirs.clear();
});

function ctx(): ToolContext {
  return {
    cwd: mkdtempSync(join(tmpdir(), "yukino-rf-img-")),
    fileStateCache: new FileStateCache(),
  };
}

function blocksOf(blocks: ToolResultContentBlock[] | undefined) {
  if (!blocks) {
    throw new Error("expected content blocks");
  }
  return blocks;
}

describe("ReadFileTool images", () => {
  it.each(["attachment", "attachment.bin"])(
    "reads images from magic bytes with filename %s",
    async (filename) => {
      const context = ctx();
      const image = Buffer.concat([PNG_MAGIC, Buffer.from("tiny-png")]);
      const file = join(context.cwd, filename);
      writeFileSync(file, image);
      const result = await new ReadFileTool().execute(context, {
        file_path: file,
      });
      expect(result.output).toBe("[Image: image/png]");
      expect(blocksOf(result.contentBlocks)[0]).toMatchObject({
        type: "image",
        source: { data: image.toString("base64") },
      });
    },
  );
  it("returns a text label plus an inline image block for a png", async () => {
    const c = ctx();
    const buf = Buffer.concat([PNG_MAGIC, Buffer.from("tiny-png")]);
    const p = join(c.cwd, "shot.png");
    writeFileSync(p, buf);

    const result = await new ReadFileTool().execute(c, { file_path: p });
    expect(result.isError).toBe(false);
    expect(result.output).toBe("[Image: image/png]");
    const blocks = blocksOf(result.contentBlocks);
    const block = blocks[0];
    const source = isRecord(block) ? block.source : null;
    expect(isRecord(block) ? block.type : null).toBe("image");
    expect(isRecord(source) ? source.media_type : null).toBe("image/png");
    expect(isRecord(source) ? source.data : null).toBe(buf.toString("base64"));
  });

  it("detects the media type from magic bytes, not the extension", async () => {
    const c = ctx();
    const buf = Buffer.concat([JPEG_MAGIC, Buffer.from("jpeg-bytes")]);
    const p = join(c.cwd, "actually-jpeg.png");
    writeFileSync(p, buf);

    const result = await new ReadFileTool().execute(c, { file_path: p });
    expect(result.isError).toBe(false);
    expect(result.output).toBe("[Image: image/jpeg]");
    const block = blocksOf(result.contentBlocks)[0];
    const source = isRecord(block) ? block.source : null;
    expect(isRecord(source) ? source.media_type : null).toBe("image/jpeg");
  });

  it("records the image read in fileStateCache", async () => {
    const c = ctx();
    const p = join(c.cwd, "shot.png");
    writeFileSync(p, Buffer.concat([PNG_MAGIC, Buffer.from("x")]));

    await new ReadFileTool().execute(c, { file_path: p });
    // A recorded, unmodified file passes the edit gate.
    expect(c.fileStateCache?.check(p)).toEqual({ ok: true });
  });

  it("errors on an image-extension file with non-image contents", async () => {
    const c = ctx();
    const p = join(c.cwd, "fake.png");
    writeFileSync(p, "just text pretending to be a png");

    const result = await new ReadFileTool().execute(c, { file_path: p });
    expect(result.isError).toBe(true);
    expect(result.output).toContain("Error reading image");
  });

  it("records an empty plan file as a text read before writing", async () => {
    const context = ctx();
    const file = join(context.cwd, "plan.md");
    writeFileSync(file, "");
    const read = await new ReadFileTool().execute(context, { file_path: file });
    expect(read.isError).toBe(false);
    expect(context.fileStateCache?.check(file)).toEqual({ ok: true });
    const write = await new WriteFileTool().execute(context, {
      file_path: file,
      content: "# Plan\n",
    });
    expect(write.isError).toBe(false);
  });

  it("still reads text files with line numbers (regression)", async () => {
    const c = ctx();
    const p = join(c.cwd, "a.txt");
    writeFileSync(p, "line one\nline two");

    const result = await new ReadFileTool().execute(c, { file_path: p });
    expect(result.isError).toBe(false);
    expect(result.output).toBe("1\tline one\n2\tline two");
  });
});
