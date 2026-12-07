import { RequestError, type ContentBlock } from "@agentclientprotocol/sdk";

import type { PromptInput } from "@/sdk/types.js";
import { IMAGE_MEDIA_TYPES } from "@/tools/constants.js";
import { isRecord } from "@/utils/record.js";

export function textBlock(text: string): ContentBlock {
  return { type: "text", text };
}

function imageAttachment(mimeType: string, data: string) {
  return {
    type: "image",
    source: { type: "base64", media_type: mimeType, data },
  };
}

export function toPromptInput(prompt: ContentBlock[]): PromptInput {
  const blocks = prompt.map((block): Record<string, unknown> => {
    switch (block.type) {
      case "text":
        return { type: "text", text: block.text };
      case "image":
        if (IMAGE_MEDIA_TYPES.has(block.mimeType)) {
          return imageAttachment(block.mimeType, block.data);
        }
        throw RequestError.invalidParams(
          { mimeType: block.mimeType },
          "Unsupported image MIME type",
        );
      case "resource_link":
        return {
          type: "text",
          text: `${block.title ?? block.name} (${block.uri})${block.description ? `\n${block.description}` : ""}`,
        };
      case "resource": {
        const resource = block.resource;
        if ("text" in resource) {
          return { type: "text", text: `${resource.uri}\n${resource.text}` };
        }
        if (resource.mimeType && IMAGE_MEDIA_TYPES.has(resource.mimeType)) {
          return imageAttachment(resource.mimeType, resource.blob);
        }
        throw RequestError.invalidParams(
          { mimeType: resource.mimeType },
          "Unsupported embedded resource MIME type",
        );
      }
      case "audio":
        throw RequestError.invalidParams(
          undefined,
          "Audio prompts are unsupported",
        );
    }
  });
  const firstAttachment = blocks.findIndex((block) => block.type !== "text");
  const text = blocks
    .slice(0, firstAttachment < 0 ? blocks.length : firstAttachment)
    .map((block) => block.text)
    .join("\n");
  if (firstAttachment >= 0) {
    return { text, attachments: blocks.slice(firstAttachment) };
  }
  if (!text.trim()) {
    throw RequestError.invalidParams(undefined, "Prompt is empty");
  }
  return { text };
}

export function* toAcpContent(
  content: string | unknown[],
): Iterable<ContentBlock> {
  if (typeof content === "string") {
    if (content) {
      yield textBlock(content);
    }
    return;
  }
  for (const block of content) {
    if (!isRecord(block)) {
      continue;
    }
    if (block.type === "text" && typeof block.text === "string" && block.text) {
      yield textBlock(block.text);
    } else if (
      block.type === "image" &&
      isRecord(block.source) &&
      block.source.type === "base64" &&
      typeof block.source.media_type === "string" &&
      typeof block.source.data === "string"
    ) {
      yield {
        type: "image",
        mimeType: block.source.media_type,
        data: block.source.data,
      };
    } else if (
      block.type === "document" &&
      isRecord(block.source) &&
      block.source.type === "base64" &&
      typeof block.source.media_type === "string" &&
      typeof block.source.data === "string"
    ) {
      yield {
        type: "resource",
        resource: {
          uri: "urn:yukino:attachment",
          mimeType: block.source.media_type,
          blob: block.source.data,
        },
      };
    }
  }
}
