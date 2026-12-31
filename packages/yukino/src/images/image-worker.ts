import { registerHooks } from "node:module";
import { parentPort, workerData } from "node:worker_threads";

import { fileTypeFromBuffer } from "file-type";
import type { Sharp } from "sharp";

import { IMAGE_WORKER_TIMEOUT_ERROR } from "./constants.ts";
import type {
  ImageMediaType,
  ImageWorkerData,
  ScreenshotOptions,
} from "./types.js";

// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment
const {
  request,
  deadline,
  maxDimension,
  maxBytes,
  maxPixels,
}: ImageWorkerData = workerData;

interface Size {
  width: number;
  height: number;
}

async function loadSharp() {
  // sharp tries native bindings first. Isolated installs expose the WASM
  // fallback to Yukino but not necessarily to sharp's own require().
  const hooks = registerHooks({
    resolve(specifier, context, nextResolve) {
      if (
        specifier.startsWith("@img/sharp-wasm32/") &&
        context.parentURL !== import.meta.url
      ) {
        return { url: import.meta.resolve(specifier), shortCircuit: true };
      }
      return nextResolve(specifier, context);
    },
  });
  try {
    return (await import("sharp")).default;
  } finally {
    hooks.deregister();
  }
}

function fit(size: Size, maxWidth: number, maxHeight: number) {
  const scale = Math.min(1, maxWidth / size.width, maxHeight / size.height);
  return {
    width: Math.max(1, Math.round(size.width * scale)),
    height: Math.max(1, Math.round(size.height * scale)),
  };
}

function crop(
  size: Size,
  screen: Size,
  options: ScreenshotOptions,
  region: number[],
) {
  if (region.length < 4) {
    throw new Error("Screenshot region requires [left, top, right, bottom].");
  }
  const x = (value: number) =>
    Math.round(
      Math.round(value * options.coordinateScaleX) *
        (size.width / screen.width),
    );
  const y = (value: number) =>
    Math.round(
      Math.round(value * options.coordinateScaleY) *
        (size.height / screen.height),
    );
  const left = Math.max(0, Math.min(size.width - 1, x(region[0])));
  const top = Math.max(0, Math.min(size.height - 1, y(region[1])));
  return {
    left,
    top,
    width: Math.max(1, Math.min(size.width, x(region[2])) - left),
    height: Math.max(1, Math.min(size.height, y(region[3])) - top),
  };
}

function remainingSeconds() {
  const remaining = deadline - performance.now();
  if (remaining <= 0) {
    throw new Error(IMAGE_WORKER_TIMEOUT_ERROR);
  }
  // sharp accepts whole seconds. The parent enforces the exact deadline.
  return Math.ceil(remaining / 1000);
}

async function encode(image: Sharp, mediaType: ImageMediaType, screen?: Size) {
  const { data, info } = await image
    .timeout({ seconds: remainingSeconds() })
    .toBuffer({ resolveWithObject: true });
  if (data.length > maxBytes) {
    return;
  }
  return {
    data: data.toString("base64"),
    mediaType,
    byteLength: data.length,
    width: info.width,
    height: info.height,
    screenWidth: screen?.width ?? info.width,
    screenHeight: screen?.height ?? info.height,
  };
}

async function processImage() {
  const bytes = Buffer.from(
    request.bytes.buffer,
    request.bytes.byteOffset,
    request.bytes.byteLength,
  );
  const type = await fileTypeFromBuffer(bytes);
  if (
    !type ||
    !["image/png", "image/jpeg", "image/webp", "image/gif"].includes(type.mime)
  ) {
    throw new Error("Unsupported image format.");
  }

  // libvips may report only the first frame, which can be smaller than the GIF canvas.
  if (
    type.mime === "image/gif" &&
    bytes.readUInt16LE(6) * bytes.readUInt16LE(8) > maxPixels
  ) {
    throw new Error("Image exceeds the pixel limit.");
  }
  const sharp = await loadSharp();
  remainingSeconds();
  const image = sharp(bytes, { limitInputPixels: maxPixels, pages: 1 });
  const metadata = await image.metadata();
  let size: Size = metadata;
  const options = request.screenshot;
  let screen: Size | undefined;
  if (options) {
    screen = {
      width: options.screenWidth > 0 ? options.screenWidth : size.width,
      height: options.screenHeight > 0 ? options.screenHeight : size.height,
    };
    if (options.region) {
      const area = crop(size, screen, options, options.region);
      image.extract(area);
      size = area;
    } else {
      size = fit(screen, options.maxWidth, options.maxHeight);
    }
    if (size.width * size.height > maxPixels) {
      throw new Error("Screenshot exceeds the pixel limit.");
    }
    const png = await encode(
      image
        .clone()
        .resize(size.width, size.height, { fit: "fill" })
        .png({ compressionLevel: 9 }),
      "image/png",
      screen,
    );
    if (png) {
      return png;
    }
  }

  const preservePng = metadata.format === "png" || metadata.format === "gif";
  let { width, height } = fit(size, maxDimension, maxDimension);
  for (let attempt = 0; attempt < 3; attempt++) {
    // Build each attempt from the original crop so sharp can shrink during decode.
    const resized = image.clone().resize(width, height, { fit: "fill" });
    if (
      preservePng &&
      (!screen || width !== size.width || height !== size.height)
    ) {
      const png = await encode(
        resized.clone().png({ compressionLevel: 9 }),
        "image/png",
        screen,
      );
      if (png) {
        return png;
      }
    }
    for (const quality of [80, 60, 40, 20]) {
      const jpeg = await encode(
        resized.clone().flatten().jpeg({ quality }),
        "image/jpeg",
        screen,
      );
      if (jpeg) {
        return jpeg;
      }
    }
    width = Math.max(1, Math.round(width / 2));
    height = Math.max(1, Math.round(height / 2));
  }
  throw new Error("Unable to compress image under the API limit.");
}

try {
  parentPort?.postMessage({ image: await processImage() });
} catch (error) {
  parentPort?.postMessage({
    error: error instanceof Error ? error.message : String(error),
  });
}
