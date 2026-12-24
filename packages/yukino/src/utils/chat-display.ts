import { AT_REF_LINE_RANGE_RE, AT_REF_RE } from "../conversation/constants.js";

import { escapeXml } from "./xml.js";

const INTERNAL_TAG_OR_CODE =
  /`+|^ {0,3}~{3,}|<(\/?)(system-reminder|project_context|branch-summary-data|file-operations)(?:[ \t][^<>\r\n]*)?>/gimu;
const UPLOADED_IMAGE =
  /(?:^|[/\\])file-history[/\\](?:upload-[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}-[\w.-]{1,80}|[\da-f]{16})\.(?:png|jpe?g|gif|webp)$/iu;
const ATTACHMENT_HEADER =
  /\r?\n\r?\n<(?:file path="([^\r\n]+?)"(?: lines="\d+-\d+")?>|image type="base64" media_type="image\/(?:png|jpe?g|gif|webp)" path="([^\r\n]+?)" \/>)(?=\r?\n|$)/u;

export function hasMessageText(text: string): boolean {
  return /[^\s\u200B-\u200D\u2060]/u.test(text);
}

export function withoutInternalBlocks(text: string, streaming = false): string {
  if (!text.includes("<")) {
    return text;
  }
  let visible = "";
  let cursor = 0;
  let code = "";
  let hidden = "";
  let depth = 0;
  let opening = 0;
  let previous = 0;
  for (const match of text.matchAll(INTERNAL_TAG_OR_CODE)) {
    const [token, closing, name] = match;
    const tag = name?.toLowerCase();
    if (hidden) {
      if (tag !== hidden || token.endsWith("/>")) {
        continue;
      }
      depth += closing ? -1 : 1;
      if (!depth) {
        cursor = match.index + token.length;
        hidden = "";
      }
      continue;
    }
    if (
      code &&
      code.length < 3 &&
      text.slice(previous, match.index).includes("\n")
    ) {
      code = "";
    }
    previous = match.index + token.length;
    if (!tag) {
      const marker = token.trim();
      if (!code) {
        code = marker;
      } else if (marker === code) {
        code = "";
      }
      continue;
    }
    if (code || closing) {
      continue;
    }
    visible += text.slice(cursor, match.index);
    cursor = match.index + token.length;
    if (!token.endsWith("/>")) {
      hidden = tag;
      depth = 1;
      opening = match.index;
    }
  }
  // Branch previews and live responses can end inside a private block.
  if (hidden) {
    if (streaming) {
      return visible;
    }
    const line = text.slice(text.lastIndexOf("\n", opening) + 1, opening);
    return line.trim() ? visible + text.slice(opening) : visible;
  }
  if (streaming && !code) {
    // Hold an unfinished tag until the next chunk identifies it.
    const start = text.lastIndexOf("<");
    if (
      start >= cursor &&
      /^<(?:[a-z][\w-]*(?:[ \t][^<>\r\n]*)?)?$/iu.test(text.slice(start))
    ) {
      return visible + text.slice(cursor, start);
    }
  }
  return visible + text.slice(cursor);
}

function mentionPath(match: RegExpExecArray): string {
  return match[1] ?? match[2] ?? match[3] ?? match[4] ?? match[5];
}

function originalPrompt(text: string): string {
  const header = ATTACHMENT_HEADER.exec(text);
  if (!header) {
    return text;
  }
  const prompt = text.slice(0, header.index);
  const path = header[1] ?? header[2];
  for (const match of prompt.matchAll(AT_REF_RE)) {
    const ref = mentionPath(match);
    const file = AT_REF_LINE_RANGE_RE.exec(ref)?.[1] ?? ref;
    if (
      path === file ||
      path === escapeXml(file) ||
      path === JSON.stringify(file).slice(1, -1)
    ) {
      return prompt;
    }
  }
  return text;
}

function displayMentions(text: string): string {
  const prompt = originalPrompt(text);
  let visible = "";
  let cursor = 0;
  for (const match of prompt.matchAll(AT_REF_RE)) {
    const path = mentionPath(match);
    if (/[\r\n]/u.test(path)) {
      continue;
    }
    const start = match.index + (/^[\s(\uff08]/u.test(match[0]) ? 1 : 0);
    const end = match.index + match[0].length;
    if (UPLOADED_IMAGE.test(path)) {
      visible += prompt.slice(cursor, start) + "[Image]";
    } else if (
      match[3] &&
      (start === 0 || prompt[start - 1] === "\n") &&
      (end === prompt.length || /[\r\n]/u.test(prompt[end])) &&
      /[/\\][^/\\\r\n]+\.(?:png|jpe?g|gif|webp)$/iu.test(path)
    ) {
      visible +=
        prompt.slice(cursor, start) + `[Image: ${path.split(/[/\\]/u).at(-1)}]`;
    } else {
      continue;
    }
    cursor = end;
  }
  return visible + prompt.slice(cursor);
}

export function displayMessage(text: string): string {
  const visible = withoutInternalBlocks(
    text.includes("@") ? displayMentions(text) : text,
  );
  return hasMessageText(visible) ? visible.trimEnd() : "";
}
