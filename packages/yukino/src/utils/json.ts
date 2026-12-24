import { configure } from "safe-stable-stringify";

const stringify = configure({ strict: true });

export function stableStringify(value: unknown): string | undefined {
  return stringify(value);
}

export function extractJsonOutput(text: string): unknown {
  try {
    const value: unknown = JSON.parse(text);
    return value;
  } catch {
    /* Look for JSON in the final response. */
  }
  let output: unknown;
  let offset = 0;
  for (const match of text.matchAll(/```[\w-]*\s*\n([\s\S]*?)\n?```/gu)) {
    try {
      output = JSON.parse(match[1]);
      offset = match.index + match[0].length;
    } catch {
      continue;
    }
  }
  for (let start = offset; start < text.length; start++) {
    if (text[start] !== "{" && text[start] !== "[") {
      continue;
    }
    const stack: string[] = [];
    let quoted = false;
    for (let end = start; end < text.length; end++) {
      const char = text[end];
      if (quoted) {
        if (char === "\\") {
          end++;
        } else if (char === '"') {
          quoted = false;
        }
        continue;
      }
      if (char === '"') {
        quoted = true;
      } else if (char === "{" || char === "[") {
        stack.push(char);
      } else if (char === "}" || char === "]") {
        if (stack.pop() !== (char === "}" ? "{" : "[")) {
          break;
        }
        if (stack.length === 0) {
          try {
            output = JSON.parse(text.slice(start, end + 1));
          } catch {
            // Keep the previous valid result.
          }
          start = end;
          break;
        }
      }
    }
  }
  if (output !== undefined) {
    return output;
  }
  throw new Error("No valid JSON output");
}
