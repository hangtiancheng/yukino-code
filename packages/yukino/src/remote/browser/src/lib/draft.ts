import { formatAtMention } from "@/conversation/mention.js";
import { hasMessageText } from "@/utils/chat-display.js";

export function draftContent(
  text: string,
  images: readonly { path?: string }[],
) {
  const parts = hasMessageText(text) ? [text.trim()] : [];
  for (const image of images) {
    if (!image.path) {
      return "";
    }
    parts.push(formatAtMention(image.path));
  }
  return parts.join("\n");
}
