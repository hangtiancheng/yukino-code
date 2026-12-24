import { i18n } from "./i18n";
import { randomUUID } from "expo-crypto";
import { File } from "expo-file-system";
import { launchImageLibraryAsync } from "expo-image-picker";
import { useEffect, useState } from "react";
import {
  MAX_IMAGES_PER_MESSAGE,
  MAX_CLIPBOARD_IMAGE_BYTES,
} from "@/images/constants";
import { finishUpload, type DraftImage } from "./attachments";
import type { ChatApi } from "./chat";
import type { Send } from "./connection";

export function useImageAttachments(chat: ChatApi, send: Send) {
  const {
    state: { imageResults, connection },
    consumeImageResult,
  } = chat;
  const [images, setImages] = useState<DraftImage[]>([]);
  const [notice, setNotice] = useState("");
  const next = images.find((image) => !image.path && !image.error);
  const remaining = MAX_IMAGES_PER_MESSAGE - images.length;

  const result =
    next && imageResults.find((item) => item.clientId === next.clientId);
  if (result) setImages(finishUpload(images, result.clientId, result));

  useEffect(() => {
    for (const result of imageResults) {
      consumeImageResult(result.clientId);
    }
  }, [imageResults, consumeImageResult]);

  useEffect(() => {
    // Returning from the system picker can land mid-reconnect. Wait for the
    // socket instead of failing the draft, which would need a manual retry.
    if (!next || connection !== "connected") return;
    const { clientId, uri, name, base64 } = next;
    let active = true;
    function fail(message: string) {
      if (active)
        setImages((current) => finishUpload(current, clientId, { message }));
    }
    async function upload() {
      const file = base64 ? undefined : new File(uri);
      if (file && file.size > MAX_CLIPBOARD_IMAGE_BYTES) {
        fail(i18n.t("images.tooLarge"));
        return;
      }
      const dataBase64 = file ? await file.base64() : base64;
      if (!active) return;
      if (
        !dataBase64 ||
        dataBase64.length > 4 * Math.ceil(MAX_CLIPBOARD_IMAGE_BYTES / 3)
      ) {
        fail(i18n.t("images.tooLarge"));
        return;
      }
      if (!send({ type: "image_upload", data: { clientId, name, dataBase64 } }))
        fail(i18n.t("images.disconnected"));
    }
    const timer = setTimeout(() => {
      fail(i18n.t("images.timeout"));
      active = false;
    }, 45000);
    void upload().catch(() => {
      fail(i18n.t("images.readFailed"));
    });
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [next, connection, send]);

  async function attach() {
    if (remaining <= 0) return;
    try {
      const result = await launchImageLibraryAsync({
        mediaTypes: ["images"],
        base64: process.env.EXPO_OS !== "android",
        allowsMultipleSelection: true,
        selectionLimit: remaining,
        quality: 0.85,
      });
      if (result.canceled) return;
      if (result.assets.length > remaining) {
        setNotice(i18n.t("images.limit", { count: remaining }));
        return;
      }
      const picked = result.assets.map(({ uri, fileName, base64 }) => ({
        base64: base64 ?? undefined,
        clientId: randomUUID(),
        uri,
        name: fileName ?? "image.jpg",
      }));
      setImages((current) => [...current, ...picked]);
      setNotice("");
    } catch {
      setNotice(i18n.t("images.readFailed"));
    }
  }

  return { images, attach, notice, setNotice, remaining, setImages };
}
