import { randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

import sharp from "sharp";
import { beforeAll, describe, expect, it } from "vitest";

import {
  MAX_DIMENSION_PX,
  MAX_IMAGE_BYTES_PASSTHROUGH,
} from "@/images/constants.js";
import {
  isImagePath,
  getMediaType,
  sniffMediaType,
  ImageTooLargeError,
  loadImageAttachment,
  maybeResizeAndDownsampleImage,
  processImage,
  processScreenshot,
} from "@/images/index.js";

const TEST_PNG_PATH = join(
  dirname(fileURLToPath(import.meta.url)),
  "fixtures",
  "test.png",
);

const PNG_MAGIC = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lRkAAAAASUVORK5CYII=",
  "base64",
);
const JPEG_MAGIC = Buffer.from([0xff, 0xd8, 0xff, 0xe0]);
const GIF_MAGIC = Buffer.from("GIF89a", "ascii");
const WEBP_MAGIC = Buffer.concat([
  Buffer.from("RIFF", "ascii"),
  Buffer.alloc(4),
  Buffer.from("WEBP", "ascii"),
]);

function noiseImage(width: number, height: number) {
  return sharp(randomBytes(width * height * 3), {
    raw: { width, height, channels: 3 },
  });
}

let oversizedPng: Buffer;
let oversizedJpeg: Buffer;
let oversizedWebp: Buffer;

beforeAll(async () => {
  const noise = noiseImage(1600, 1600);
  [oversizedPng, oversizedJpeg, oversizedWebp] = await Promise.all([
    noise.clone().png().toBuffer(),
    noiseImage(3000, 3000).jpeg({ quality: 100 }).toBuffer(),
    noise.clone().webp({ lossless: true, effort: 0 }).toBuffer(),
  ]);
  for (const bytes of [oversizedPng, oversizedJpeg, oversizedWebp]) {
    expect(bytes.length).toBeGreaterThan(MAX_IMAGE_BYTES_PASSTHROUGH);
  }
}, 60_000);

describe("detect", () => {
  it("maps extensions to media types", () => {
    expect(getMediaType("a/b/shot.png")).toBe("image/png");
    expect(getMediaType("shot.JPG")).toBe("image/jpeg");
    expect(getMediaType("shot.jpeg")).toBe("image/jpeg");
    expect(getMediaType("anim.gif")).toBe("image/gif");
    expect(getMediaType("pic.webp")).toBe("image/webp");
    expect(getMediaType("doc.txt")).toBeNull();
    expect(isImagePath("x.png")).toBe(true);
    expect(isImagePath("x.ts")).toBe(false);
  });

  it("sniffs magic bytes", async () => {
    expect(await sniffMediaType(PNG_MAGIC)).toBe("image/png");
    expect(await sniffMediaType(JPEG_MAGIC)).toBe("image/jpeg");
    expect(await sniffMediaType(GIF_MAGIC)).toBe("image/gif");
    expect(await sniffMediaType(WEBP_MAGIC)).toBe("image/webp");
    expect(await sniffMediaType(Buffer.from("not an image at all"))).toBeNull();
    expect(await sniffMediaType(Buffer.alloc(0))).toBeNull();
  });

  it("sniffs the real test image as JPEG despite its .png extension", async () => {
    const buf = readFileSync(TEST_PNG_PATH);
    expect(getMediaType(TEST_PNG_PATH)).toBe("image/png");
    expect(await sniffMediaType(buf)).toBe("image/jpeg");
  });
});

describe("loadImageAttachment (real file)", () => {
  it("loads tests/fixtures/test.png with magic bytes winning over the extension", async () => {
    const buf = readFileSync(TEST_PNG_PATH);
    const attachment = await loadImageAttachment(TEST_PNG_PATH);
    // ~123KB is under the passthrough target: the payload must be untouched.
    expect(attachment.mediaType).toBe("image/jpeg");
    expect(attachment.data).toBe(buf.toString("base64"));
    expect(attachment.byteLength).toBe(buf.length);
    expect(attachment.sourcePath).toBe(TEST_PNG_PATH);
  });
});

describe("maybeResizeAndDownsampleImage", () => {
  it("passes small images through byte-identical without re-encoding", async () => {
    const buf = readFileSync(TEST_PNG_PATH);
    const result = await maybeResizeAndDownsampleImage(buf, "image/jpeg");
    expect(result.data).toBe(buf.toString("base64"));
    expect(result.mediaType).toBe("image/jpeg");
    expect(result.byteLength).toBe(buf.length);
  });

  it("passes through exactly the raw byte limit", async () => {
    const bytes = Buffer.alloc(MAX_IMAGE_BYTES_PASSTHROUGH);
    PNG_MAGIC.copy(bytes);
    const result = await maybeResizeAndDownsampleImage(bytes, "image/png");
    expect(result.byteLength).toBe(bytes.length);
    expect(Buffer.from(result.data, "base64").equals(bytes)).toBe(true);
  });

  it("rejects empty buffers", async () => {
    await expect(
      maybeResizeAndDownsampleImage(Buffer.alloc(0), "image/png"),
    ).rejects.toThrow(ImageTooLargeError);
  });

  it("compresses an oversized PNG via the JPEG ladder, keeping dimensions", async () => {
    const result = await maybeResizeAndDownsampleImage(
      oversizedPng,
      "image/png",
    );
    expect(result.mediaType).toBe("image/jpeg");
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
    // Noise cannot be compressed as PNG, so the ladder falls through to JPEG.
    // 1600px is already under the cap and must not be rescaled.
    const image = await sharp(Buffer.from(result.data, "base64")).metadata();
    expect(`image/${image.format}`).toBe("image/jpeg");
    expect(image.width).toBe(1600);
    expect(image.height).toBe(1600);
  }, 50_000);

  it("compresses an oversized JPEG via the quality ladder and caps dimensions at 2000px", async () => {
    const result = await maybeResizeAndDownsampleImage(
      oversizedJpeg,
      "image/jpeg",
    );
    expect(result.mediaType).toBe("image/jpeg");
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
    const image = await sharp(Buffer.from(result.data, "base64")).metadata();
    expect(`image/${image.format}`).toBe("image/jpeg");
    expect(image.width).toBe(MAX_DIMENSION_PX);
    expect(image.height).toBe(MAX_DIMENSION_PX);
  }, 50_000);

  it("round-trips the compressed payload as valid base64 binary", async () => {
    const result = await maybeResizeAndDownsampleImage(
      oversizedJpeg,
      "image/jpeg",
    );
    const decoded = Buffer.from(result.data, "base64");
    expect(decoded.length).toBe(result.byteLength);
    expect(await sniffMediaType(decoded)).toBe("image/jpeg");
  }, 30_000);

  it("compresses an oversized WebP into a decodable image", async () => {
    const result = await maybeResizeAndDownsampleImage(
      oversizedWebp,
      "image/webp",
    );
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
    const image = await sharp(Buffer.from(result.data, "base64")).metadata();
    expect(image.width).toBe(1600);
    expect(image.height).toBe(1600);
    expect(`image/${image.format}`).toBe(result.mediaType);
  });

  it("compresses a 48MP JPEG", async () => {
    const jpeg = readFileSync(new URL("./fixtures/48mp.jpg", import.meta.url));
    const input = Buffer.concat([
      jpeg,
      Buffer.alloc(MAX_IMAGE_BYTES_PASSTHROUGH),
    ]);
    const result = await maybeResizeAndDownsampleImage(input, "image/jpeg");
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
    const image = await sharp(Buffer.from(result.data, "base64")).metadata();
    expect(image.width).toBe(2000);
    expect(image.height).toBe(1500);
  });

  it("keeps the event loop responsive during image processing", async () => {
    let ticks = 0;
    const timer = setInterval(() => ticks++, 10);
    try {
      await maybeResizeAndDownsampleImage(oversizedPng, "image/png");
      expect(ticks).toBeGreaterThan(2);
    } finally {
      clearInterval(timer);
    }
  });

  it("cancels a running worker and processes the next image", async () => {
    const controller = new AbortController();
    const reason = new Error("cancel image processing");
    const processing = maybeResizeAndDownsampleImage(
      oversizedPng,
      "image/png",
      controller.signal,
    );
    const assertion = expect(processing).rejects.toBe(reason);
    await delay(30);
    controller.abort(reason);
    await assertion;
    const result = await maybeResizeAndDownsampleImage(
      oversizedJpeg,
      "image/jpeg",
    );
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
  });

  it("cancels a queued image without waiting for the active image", async () => {
    let finished = false;
    const active = maybeResizeAndDownsampleImage(
      oversizedPng,
      "image/png",
    ).then(() => {
      finished = true;
    });
    const controller = new AbortController();
    const reason = new Error("cancel queued image");
    const queued = maybeResizeAndDownsampleImage(
      oversizedPng,
      "image/png",
      controller.signal,
    );
    controller.abort(reason);
    await expect(queued).rejects.toBe(reason);
    expect(finished).toBe(false);
    await active;
  });

  it("throws ImageTooLargeError on an oversized corrupt buffer", async () => {
    const corrupt = Buffer.concat([
      PNG_MAGIC.subarray(0, 8),
      Buffer.alloc(MAX_IMAGE_BYTES_PASSTHROUGH, 0xab),
    ]);
    await expect(
      maybeResizeAndDownsampleImage(corrupt, "image/png"),
    ).rejects.toThrow(ImageTooLargeError);
    await expect(
      maybeResizeAndDownsampleImage(corrupt, "image/png"),
    ).rejects.toThrow(/compression failed/);
  });

  it("still passes a small corrupt buffer through without decoding", async () => {
    const corrupt = Buffer.concat([PNG_MAGIC, Buffer.alloc(1024, 0xab)]);
    const result = await maybeResizeAndDownsampleImage(corrupt, "image/png");
    expect(result.data).toBe(corrupt.toString("base64"));
  });
});

describe("worker input validation", () => {
  it("rejects vector and unsupported raster inputs", async () => {
    for (const bytes of [
      Buffer.from(
        '<svg width="1" height="1" xmlns="http://www.w3.org/2000/svg"/>',
      ),
      await noiseImage(3, 2).tiff().toBuffer(),
    ]) {
      await expect(processImage({ bytes })).rejects.toThrow(
        "Unsupported image format",
      );
    }
  });

  it("rejects oversized dimensions before decoding the pixels", async () => {
    const bytes = await noiseImage(3, 2).gif().toBuffer();
    bytes.writeUInt16LE(10001, 6);
    bytes.writeUInt16LE(10000, 8);
    await expect(processImage({ bytes })).rejects.toThrow(/pixel limit/i);
  });

  it("preserves transparency when converting GIF to PNG", async () => {
    const bytes = await sharp({
      create: { width: 3, height: 2, channels: 4, background: "transparent" },
    })
      .gif()
      .toBuffer();
    const result = await processImage({ bytes });
    expect(result).toMatchObject({
      mediaType: "image/png",
      width: 3,
      height: 2,
    });
    const pixel = await sharp(Buffer.from(result.data, "base64"))
      .raw()
      .toBuffer();
    expect(pixel[3]).toBe(0);
  });
});

describe("screenshot processing", () => {
  it("places the first animated WebP frame on its transparent canvas", async () => {
    const bytes = readFileSync(
      new URL(
        "../../../apps/yukino/images/testdata/animated.webp",
        import.meta.url,
      ),
    );
    const result = await processScreenshot(bytes, {
      coordinateScaleX: 1,
      coordinateScaleY: 1,
      screenWidth: 0,
      screenHeight: 0,
      maxWidth: 32,
      maxHeight: 24,
    });
    expect(result).toMatchObject({
      width: 32,
      height: 24,
      mediaType: "image/png",
    });
    const pixels = await sharp(Buffer.from(result.data, "base64"))
      .ensureAlpha()
      .raw()
      .toBuffer();
    for (const [x, y] of [
      [0, 0],
      [7, 4],
      [8, 4],
      [23, 19],
      [24, 20],
    ]) {
      const start = 4 * (32 * y + x);
      expect([...pixels.subarray(start, start + 4)]).toEqual(
        x >= 8 && x < 24 && y >= 4 && y < 20 ? [255, 0, 0, 255] : [0, 0, 0, 0],
      );
    }
  });

  it("keeps the logical screen size when a large crop falls back to JPEG", async () => {
    const result = await processScreenshot(oversizedPng, {
      screenWidth: 800,
      screenHeight: 800,
      maxWidth: 400,
      maxHeight: 400,
      coordinateScaleX: 2,
      coordinateScaleY: 2,
      region: [50, 25, 400, 400],
    });
    expect(result).toMatchObject({
      mediaType: "image/jpeg",
      width: 1400,
      height: 1500,
      screenWidth: 800,
      screenHeight: 800,
    });
    expect(result.byteLength).toBeLessThanOrEqual(MAX_IMAGE_BYTES_PASSTHROUGH);
    expect(await sniffMediaType(Buffer.from(result.data, "base64"))).toBe(
      "image/jpeg",
    );
  });

  it("normalizes Retina pixels and crops using the displayed coordinate space", async () => {
    const png = await sharp({
      create: { width: 2000, height: 1000, channels: 4, background: "#0a141e" },
    })
      .png()
      .toBuffer();
    const options = {
      screenWidth: 1000,
      screenHeight: 500,
      maxWidth: 1366,
      maxHeight: 768,
      coordinateScaleX: 1,
      coordinateScaleY: 1,
    };
    const screenshot = await processScreenshot(png, options);
    expect(screenshot).toMatchObject({
      width: 1000,
      height: 500,
      screenWidth: 1000,
      screenHeight: 500,
    });
    await expect(
      processScreenshot(png, { ...options, region: [0, 0, 1] }),
    ).rejects.toThrow(/region requires/);
    const edge = await processScreenshot(png, {
      ...options,
      region: [1000, 500, 1001, 501],
    });
    expect(edge).toMatchObject({
      width: 1,
      height: 1,
      screenWidth: 1000,
      screenHeight: 500,
    });
    const cropped = await processScreenshot(png, {
      ...options,
      region: [100, 50, 200, 100],
    });
    const { data, info: image } = await sharp(
      Buffer.from(cropped.data, "base64"),
    )
      .ensureAlpha()
      .raw()
      .toBuffer({ resolveWithObject: true });
    expect(image.width).toBe(200);
    expect(image.height).toBe(100);
    expect(data.readUInt32BE(0)).toBe(0x0a141eff);
  });
});
