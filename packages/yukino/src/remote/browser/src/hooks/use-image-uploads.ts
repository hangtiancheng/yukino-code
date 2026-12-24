import { useEffect, useState } from "react";

import { IMAGE_UPLOAD_TIMEOUT_MS, RECONNECT_DELAY_MS } from "#/constants.js";
import type {
  ClientMessage,
  ConnectionStatus,
  ImageResultPayload,
} from "#/types.js";
import { MAX_CLIPBOARD_IMAGE_BYTES } from "@/images/constants.js";

export interface DraftImage extends ImageResultPayload {
  name: string;
  base64?: string;
}

export type SendImage = (
  message: Extract<ClientMessage, { type: "image_upload" }>,
) => boolean;

interface UploadOptions<T extends DraftImage> {
  connection: ConnectionStatus;
  connectionRevision: number;
  imageResults: ImageResultPayload[];
  consumeImageResult: (clientId: string) => void;
  read: (image: T, signal: AbortSignal) => Promise<string | undefined>;
  send: SendImage;
  errors: {
    expired: string;
    failed: string;
    tooLarge: string;
    readFailed: string;
    timeout: string;
  };
}

export function finishUpload<T extends DraftImage>(
  images: T[],
  result: ImageResultPayload,
  fallback: string,
): T[] {
  return images.map((image) =>
    image.clientId !== result.clientId || image.path || image.message
      ? image
      : result.path
        ? { ...image, base64: undefined, path: result.path }
        : {
            ...image,
            message: result.message?.trim() ? result.message : fallback,
          },
  );
}

export function useImageUploads<T extends DraftImage>({
  connection,
  connectionRevision,
  imageResults,
  consumeImageResult,
  read,
  send,
  errors: { expired, failed, tooLarge, readFailed, timeout },
}: UploadOptions<T>) {
  const [images, setImages] = useState<T[]>([]);
  const next = images.find((image) => !image.path && !image.message);
  const result =
    next && imageResults.find((entry) => entry.clientId === next.clientId);
  if (result) {
    setImages(finishUpload(images, result, failed));
  } else if (next && connection === "unauthorized") {
    setImages(
      images.map((image) =>
        image.path || image.message ? image : { ...image, message: expired },
      ),
    );
  }

  useEffect(() => {
    for (const entry of imageResults) {
      consumeImageResult(entry.clientId);
    }
  }, [imageResults, consumeImageResult]);

  useEffect(() => {
    if (!next || connection !== "connected") {
      return;
    }
    const { clientId, name } = next;
    const controller = new AbortController();
    const { signal } = controller;
    let retry: ReturnType<typeof setTimeout> | undefined;
    function fail(message: string) {
      if (signal.aborted) {
        return;
      }
      controller.abort();
      clearTimeout(retry);
      setImages((current) =>
        finishUpload(current, { clientId, message }, failed),
      );
    }
    const timer = setTimeout(() => {
      fail(timeout);
    }, IMAGE_UPLOAD_TIMEOUT_MS);
    async function upload(image: T) {
      const dataBase64 = await read(image, signal);
      if (signal.aborted) {
        return;
      }
      if (
        dataBase64 === undefined ||
        dataBase64.length > 4 * Math.ceil(MAX_CLIPBOARD_IMAGE_BYTES / 3)
      ) {
        fail(tooLarge);
        return;
      }
      if (!dataBase64) {
        fail(readFailed);
        return;
      }
      const data = { clientId, name, dataBase64 };
      function attempt() {
        if (signal.aborted) {
          return;
        }
        // The socket can close before React receives the connection update.
        if (!send({ type: "image_upload", data })) {
          retry = setTimeout(attempt, RECONNECT_DELAY_MS);
        }
      }
      attempt();
    }
    void upload(next).catch(() => {
      fail(readFailed);
    });
    return () => {
      controller.abort();
      clearTimeout(timer);
      clearTimeout(retry);
    };
  }, [
    next,
    connection,
    connectionRevision,
    read,
    send,
    failed,
    tooLarge,
    readFailed,
    timeout,
  ]);

  return { images, setImages };
}
