import { i18n } from "./i18n";
import { formatAtMention } from "@/conversation/mention";
import { hasMessageText } from "./chat";

export interface DraftImage {
  clientId: string;
  uri: string;
  name: string;
  base64?: string;
  path?: string;
  error?: string;
}

export function finishUpload(
  images: DraftImage[],
  clientId: string,
  result: { path?: string; message?: string },
) {
  return images.map((image) =>
    image.clientId !== clientId || image.path || image.error
      ? image
      : result.path
        ? { ...image, base64: undefined, path: result.path }
        : {
            ...image,
            error: result.message?.trim()
              ? result.message
              : i18n.t("images.failed"),
          },
  );
}

export function draftContent(text: string, images: DraftImage[]) {
  const parts = hasMessageText(text) ? [text.trim()] : [];
  for (const image of images) {
    if (!image.path) return "";
    parts.push(formatAtMention(image.path));
  }
  return parts.join("\n");
}
