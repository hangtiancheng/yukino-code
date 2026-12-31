import { createReadStream } from "node:fs";
import { parentPort, workerData } from "node:worker_threads";

import { Bash } from "just-bash/browser";

import { grepMatch, GrepBatch, type GrepWorkerData } from "./grep-match.ts";

// RE2 treats malformed counted repetitions as literals. Skip escaped braces,
// Unicode properties and character classes when checking ripgrep syntax.
function validatePattern(pattern: string): void {
  const tokens =
    /\\(?:[pP]\{[^}]*\}|[xuU]\{[\da-fA-F]+\}|x[\da-fA-F]{2}|u[\da-fA-F]{4}|U[\da-fA-F]{8}|.)|[[\]{}\n]/gsu;
  let inClass = false;
  for (const { 0: token, index } of pattern.matchAll(tokens)) {
    if (token === "[") {
      inClass = true;
      continue;
    }
    if (token === "]") {
      inClass = false;
      continue;
    }
    if (
      inClass &&
      !(pattern[index - 1] === "[" && pattern[index + token.length] === "]")
    ) {
      continue;
    }
    if (token === "{" && !inClass) {
      if (
        !index ||
        !/^\{\s*\d+\s*(?:,\s*\d*\s*)?\}/u.test(pattern.slice(index))
      ) {
        throw new Error("regex parse error: invalid counted repetition");
      }
    }
    const code = /^\\[xuU]/u.test(token)
      ? Number.parseInt(token.slice(2).replace(/[{}]/gu, ""), 16)
      : undefined;
    if (token === "\\n" || token === "\n" || code === 10) {
      throw new Error(
        "regex parse error: newline matching requires multiline mode",
      );
    }
    if (code === 0) {
      throw new Error(
        "regex parse error: matching a NUL byte is impossible with binary detection",
      );
    }
  }
}

// RE2 uses ASCII shorthand classes. Translate common ripgrep Unicode spellings
// before passing the pattern to just-bash as a literal argv entry.
function unicodePattern(pattern: string): string {
  const word = String.raw`\p{L}\p{M}\p{N}_`;
  let inClass = false;
  return pattern.replace(
    /\\(?:[pP]\{(?:Script|sc)=|.)|[[\]]/gu,
    (token: string, index: number) => {
      switch (token) {
        case "[":
          inClass = true;
          break;
        case "]":
          inClass = false;
          break;
        case "\\d":
          return "\\p{Nd}";
        case "\\D":
          return "\\P{Nd}";
        case "\\s":
          return "\\p{White_Space}";
        case "\\S":
          return "\\P{White_Space}";
        case "\\w":
          return inClass ? word : `[${word}]`;
        case "\\W":
          if (!inClass) {
            return `[^${word}]`;
          }
          break;
        case "\\b":
          if (
            index === 0 &&
            /^(?:[\p{L}\p{N}_]|\\[wd])/u.test(pattern.slice(2))
          ) {
            return `(?:^|[^${word}])`;
          }
          if (
            index + 2 === pattern.length &&
            /[\p{L}\p{N}_]/u.test(pattern[index - 1])
          ) {
            return `(?:$|[^${word}])`;
          }
          break;
        default:
          if (token.endsWith("=") && token.length > 2) {
            return token.slice(0, 3);
          }
      }
      return token;
    },
  );
}

// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment
const {
  cwd,
  files,
  pattern,
  budget,
  maxLineBytes,
  maxFileBytes,
}: GrepWorkerData = workerData;
validatePattern(pattern);
const bash = new Bash({
  commands: ["rg"],
  executionLimits: {
    maxLoopIterations: maxFileBytes * 2,
    maxArrayElements: maxFileBytes + 1,
  },
});
const batch = new GrepBatch(budget);
const expression = unicodePattern(pattern);
async function search(path: string, stdin: string): Promise<boolean> {
  const args = ["-in", "-m", String(batch.probeCount), "--", expression];
  const result = await bash.exec("rg", { args, stdin });
  if (result.exitCode === 1) {
    return true;
  }
  if (result.exitCode !== 0) {
    const message = result.stderr.trim();
    throw new Error(
      message.startsWith("rg: invalid regex")
        ? `regex parse error: ${message}`
        : message || "Grep failed",
    );
  }
  for (const line of result.stdout.split("\n")) {
    if (!line) {
      continue;
    }
    const colon = line.indexOf(":");
    if (
      !batch.append(
        grepMatch(
          cwd,
          path,
          Number(line.slice(0, colon)),
          line.slice(colon + 1),
          maxLineBytes,
        ),
      )
    ) {
      return false;
    }
  }
  return true;
}

if (!files.length) {
  await search("", "");
}
for (const file of files) {
  const chunks = await createReadStream(file, { end: maxFileBytes })
    .toArray()
    .catch(() => undefined);
  if (!chunks) {
    continue;
  }
  const bytes = Buffer.concat(chunks);
  if (bytes.length > maxFileBytes || bytes.includes(0)) {
    continue;
  }
  if (!(await search(file, bytes.toString("utf8")))) {
    break;
  }
}
parentPort?.postMessage(batch.matches);
