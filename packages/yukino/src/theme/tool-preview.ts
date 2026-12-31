import { countLines } from "@/utils/format.js";

export function isShellTool(name: string): boolean {
  return /^(bash|powershell)$/iu.test(name);
}

export function toolPreviewLimit(name: string): number {
  if (isShellTool(name)) {
    return 5;
  }
  if (/grep/iu.test(name)) {
    return 15;
  }
  if (/glob|find|list/iu.test(name)) {
    return 20;
  }
  return name === "AskUserQuestion" ? Infinity : 10;
}

export function toolOutputPreview(name: string, output: string) {
  const text = output.trimEnd();
  const limit = toolPreviewLimit(name);
  const hidden = countLines(text) - limit;
  if (hidden <= 0) {
    return { text, hidden: 0 };
  }
  const tail = isShellTool(name);
  let edge = tail ? text.length : -1;
  for (let line = 0; line < limit; line++) {
    edge = tail
      ? text.lastIndexOf("\n", edge - 1)
      : text.indexOf("\n", edge + 1);
  }
  return { text: tail ? text.slice(edge + 1) : text.slice(0, edge), hidden };
}
