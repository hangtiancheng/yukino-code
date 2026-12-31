import { existsSync, readFileSync, statSync } from "node:fs";
import { isAbsolute, join } from "node:path";

import {
  AT_REF_LINE_RANGE_RE,
  AT_REF_RE,
  MAX_AT_REFS,
  MAX_INLINE_BYTES,
  MAX_INLINE_TOTAL_BYTES,
  MAX_RANGE_FILE_BYTES,
} from "@/conversation/constants.js";
import { MAX_IMAGES_PER_MESSAGE } from "@/images/constants.js";
import { isImagePath, loadImageAttachment } from "@/images/index.js";
import { createChildLogger } from "@/logger/index.js";
import { escapeXml } from "@/utils/xml.js";

const log = createChildLogger({ module: "at-expand" });

function parseRef(ref: string): {
  path: string;
  lineStart?: number;
  lineEnd?: number;
} {
  const m = AT_REF_LINE_RANGE_RE.exec(ref);
  if (!m) {
    return { path: ref };
  }
  const lineStart = Number.parseInt(m[2], 10);
  return {
    path: m[1],
    lineStart,
    lineEnd: m[3] ? Number.parseInt(m[3], 10) : lineStart,
  };
}

function sliceLines(
  content: string,
  lineStart: number,
  lineEnd: number,
): string {
  const all = content.split(/\r?\n/u);
  const from = Math.max(1, lineStart);
  const to = Math.min(all.length, Math.max(lineEnd, from));
  return all.slice(from - 1, to).join("\n");
}

function collectAtRefs(text: string, cwd: string): string[] {
  return [...text.matchAll(AT_REF_RE)].slice(0, MAX_AT_REFS).map((match) => {
    const ref = match[1] ?? match[2] ?? match[3] ?? match[4] ?? match[5];
    if (match[5] && !existsSync(isAbsolute(ref) ? ref : join(cwd, ref))) {
      for (const prose of [...ref.matchAll(/\p{Script=Han}+/gu)].reverse()) {
        const prefix = ref.slice(0, prose.index);
        if (
          prefix &&
          existsSync(isAbsolute(prefix) ? prefix : join(cwd, prefix))
        ) {
          return prefix;
        }
      }
    }
    return ref;
  });
}

function appendWithinLimit(
  appendix: string,
  block: string,
): { appendix: string; appended: boolean } {
  if (
    Buffer.byteLength(appendix, "utf8") + Buffer.byteLength(block, "utf8") >
    MAX_INLINE_TOTAL_BYTES
  ) {
    return { appendix, appended: false };
  }
  return { appendix: appendix + block, appended: true };
}

function appendTextFile(
  appendix: string,
  file: string,
  size: number,
  { path, lineStart, lineEnd }: ReturnType<typeof parseRef>,
): string {
  if (
    size > (lineStart === undefined ? MAX_INLINE_BYTES : MAX_RANGE_FILE_BYTES)
  ) {
    return appendix;
  }
  let content = readFileSync(file, "utf8");
  let range = "";
  if (lineStart !== undefined && lineEnd !== undefined) {
    content = sliceLines(content, lineStart, lineEnd);
    range = ` lines="${String(lineStart)}-${String(lineEnd)}"`;
  }
  if (Buffer.byteLength(content) > MAX_INLINE_BYTES) {
    return appendix;
  }
  return appendWithinLimit(
    appendix,
    `\n\n<file path="${escapeXml(path)}"${range}>\n${content}\n</file>`,
  ).appendix;
}

// Expand @path references in a user message by inlining the referenced files'
// contents (resolved relative to cwd), or just the selected line range when
// the ref carries an #L suffix. Tokens that don't resolve to a small readable
// file are left untouched.
export function expandAtRefs(text: string, cwd: string): string {
  const refs = collectAtRefs(text, cwd);
  if (refs.length === 0) {
    return text;
  }

  let appendix = "";
  const seen = new Set<string>();
  for (const ref of refs) {
    if (seen.has(ref)) {
      continue;
    }
    seen.add(ref);
    const parsed = parseRef(ref);
    const refPath = parsed.path;
    const p = isAbsolute(refPath) ? refPath : join(cwd, refPath);
    try {
      const st = statSync(p);
      if (!st.isFile()) {
        continue;
      }
      appendix = appendTextFile(appendix, p, st.size, parsed);
    } catch (err) {
      log.error({ err }, "@-mention expansion failed");
      // not a readable file → leave the @token as literal text
    }
  }
  return appendix ? text + appendix : text;
}

// Like expandAtRefs, but @references to image files (png/jpg/jpeg/gif/webp) are
// loaded as inline image content blocks instead of being inlined as (garbled)
// utf-8 text. The appendix gets an <image> placeholder so the model
// can pair each block with its @token. Image load failures are logged and
// skipped (only exceeding the per-message image limit appends an error note);
// non-image refs behave exactly like expandAtRefs.
// Returns a plain string when no image is referenced.
export async function expandAtRefsWithImages(
  text: string,
  cwd: string,
): Promise<string | Record<string, unknown>[]> {
  const refs = collectAtRefs(text, cwd);
  if (refs.length === 0) {
    return text;
  }

  let appendix = "";
  const seen = new Set<string>();
  const imageBlocks: Record<string, unknown>[] = [];
  let imageLimitNoticeAdded = false;
  for (const ref of refs) {
    if (seen.has(ref)) {
      continue;
    }
    seen.add(ref);
    const parsed = parseRef(ref);
    const refPath = parsed.path;
    const p = isAbsolute(refPath) ? refPath : join(cwd, refPath);
    try {
      const st = statSync(p);
      if (!st.isFile()) {
        continue;
      }
      if (isImagePath(p)) {
        if (imageBlocks.length >= MAX_IMAGES_PER_MESSAGE) {
          // Route the notice through the same byte budget as every other
          // appendix block, and emit it at most once regardless of how many
          // further images are over the limit.
          if (!imageLimitNoticeAdded) {
            imageLimitNoticeAdded = true;
            appendix = appendWithinLimit(
              appendix,
              `\n\nError: too many images attached (limit ${String(MAX_IMAGES_PER_MESSAGE)} per message)`,
            ).appendix;
          }
          continue;
        }
        try {
          const attachment = await loadImageAttachment(p);
          const imageBlock = {
            type: "image",
            source: {
              type: "base64",
              media_type: attachment.mediaType,
              data: attachment.data,
            },
          };
          const next = appendWithinLimit(
            appendix,
            `\n\n<image type="base64" media_type="${attachment.mediaType}" path="${escapeXml(refPath)}" />`,
          );
          if (next.appended) {
            appendix = next.appendix;
            imageBlocks.push(imageBlock);
          }
        } catch (err) {
          log.error({ err: err }, "@-mention expansion failed");
        }
      } else {
        appendix = appendTextFile(appendix, p, st.size, parsed);
      }
    } catch (err) {
      log.error({ err }, "@-mention expansion failed");
      // not a readable file → leave the @token as literal text
    }
  }
  const expanded = appendix ? text + appendix : text;
  if (imageBlocks.length === 0) {
    return expanded;
  }
  return [{ type: "text", text: expanded }, ...imageBlocks];
}
