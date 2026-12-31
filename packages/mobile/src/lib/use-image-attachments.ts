import { i18n } from "./i18n";
import { randomUUID } from "expo-crypto";
import { File } from "expo-file-system";
import { launchImageLibraryAsync } from "expo-image-picker";
import { useState } from "react";
import {
  MAX_IMAGES_PER_MESSAGE,
  MAX_CLIPBOARD_IMAGE_BYTES,
} from "@/images/constants";
import { useImageUploads, type DraftImage } from "#/hooks/use-image-uploads";
import type { ChatApi } from "./chat";
import type { Send } from "./connection";

interface Photo extends DraftImage {
  uri: string;
}

async function readPhoto({ uri, base64 }: Photo) {
  if (base64) return base64;
  const file = new File(uri);
  if (file.size > MAX_CLIPBOARD_IMAGE_BYTES) return undefined;
  return file.base64();
}

export function useImageAttachments(chat: ChatApi, send: Send) {
  const {
    state: { connection, connectionRevision, imageResults },
    consumeImageResult,
  } = chat;
  const { images, setImages } = useImageUploads({
    connection,
    connectionRevision,
    imageResults,
    consumeImageResult,
    read: readPhoto,
    send,
    errors: {
      expired: i18n.t("workspace.expired"),
      failed: i18n.t("images.failed"),
      readFailed: i18n.t("images.readFailed"),
      tooLarge: i18n.t("images.tooLarge"),
      timeout: i18n.t("images.timeout"),
    },
  });
  const [notice, setNotice] = useState("");
  const remaining = MAX_IMAGES_PER_MESSAGE - images.length;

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

  return {
    images,
    attach,
    notice,
    setNotice,
    remaining,
    setImages,
    expired: connection === "unauthorized",
  };
}
