import { readFile, stat } from "node:fs/promises";

import type { DraftAttachment } from "@shared/ipc-types";
import { getMediaType, MAX_IMAGE_INPUT_BYTES } from "@yukino.js/yukino/images";
import { nativeImage } from "electron";

const size = 144;

export async function draftAttachment(path: string): Promise<DraftAttachment> {
  const mediaType = getMediaType(path);
  if (!mediaType) {
    return { path };
  }
  try {
    const file = await stat(path);
    if (!file.isFile() || file.size > MAX_IMAGE_INPUT_BYTES) {
      return { path };
    }
    const image =
      process.platform === "linux"
        ? nativeImage.createFromBuffer(await readFile(path))
        : await nativeImage.createThumbnailFromPath(path, {
            width: size,
            height: size,
          });
    if (image.isEmpty()) {
      return { path };
    }
    const { width, height } = image.getSize();
    const thumbnail =
      Math.max(width, height) <= size
        ? image
        : image.resize(width > height ? { width: size } : { height: size });
    return { path, preview: thumbnail.toDataURL() };
  } catch {
    return { path };
  }
}
