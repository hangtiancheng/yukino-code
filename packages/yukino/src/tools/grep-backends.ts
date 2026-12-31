import { constants } from "node:fs";
import { access, realpath } from "node:fs/promises";
import { delimiter, extname, isAbsolute, join } from "node:path";
import { createInterface } from "node:readline";
import { Worker } from "node:worker_threads";

import { execa } from "execa";
import { z } from "zod";

import { createChildLogger } from "@/logger/index.js";
import {
  GREP_STDERR_MAX_BYTES,
  GREP_TIMEOUT_MS,
  GREP_TIMEOUT_ERROR,
  MAX_GREP_FILE_BYTES,
  MAX_MATCH_LINE_BYTES,
} from "@/tools/constants.js";
import {
  GrepBatch,
  grepMatch,
  type GrepBudget,
  type GrepMatch,
  type GrepWorkerData,
} from "@/tools/grep-match.js";
import { takeUtf8Prefix } from "@/tools/shell-output.js";
import type { ToolContext } from "@/tools/types.js";
import { canonicalPath, isPathWithin } from "@/utils/paths.js";

const log = createChildLogger({ module: "tools" });
const RipgrepTextSchema = z.union([
  z.object({ text: z.string() }).transform(({ text }) => text),
  z
    .object({ bytes: z.string() })
    .transform(({ bytes }) => Buffer.from(bytes, "base64").toString("utf8")),
]);
const RipgrepMessageSchema = z.discriminatedUnion("type", [
  z.object({ type: z.literal("begin") }),
  z.object({ type: z.literal("summary") }),
  z.object({
    type: z.literal("match"),
    data: z.object({
      path: RipgrepTextSchema,
      lines: RipgrepTextSchema,
      line_number: z.number().int().positive(),
    }),
  }),
  z.object({
    type: z.literal("end"),
    data: z.object({ binary_offset: z.number().nullable() }),
  }),
]);

async function* ripgrepPaths(cwd: string): AsyncGenerator<string, undefined> {
  const bundled = await import("@vscode/ripgrep").catch(() => undefined);
  if (bundled) {
    yield bundled.rgPath;
  }

  const root = canonicalPath(cwd);
  for (const dir of (process.env.PATH ?? "").split(delimiter)) {
    if (!isAbsolute(dir) || isPathWithin(cwd, dir)) {
      continue;
    }
    const path = join(dir, process.platform === "win32" ? "rg.exe" : "rg");
    try {
      const executable = await realpath(path);
      if (executable === bundled?.rgPath || isPathWithin(root, executable)) {
        continue;
      }
      await access(executable, constants.X_OK);
      yield executable;
      break;
    } catch {
      continue;
    }
  }
}

export function createGrepSearch(ctx: ToolContext, pattern: string) {
  const candidates = ripgrepPaths(ctx.cwd);
  let executable: string | undefined;
  return async (files: string[], budget: GrepBudget): Promise<GrepMatch[]> => {
    executable ??= (await candidates.next()).value;
    while (executable) {
      const matches = await nativeGrep(executable, ctx, pattern, files, budget);
      if (matches) {
        return matches;
      }
      executable = (await candidates.next()).value;
    }
    return javascriptGrep(ctx, pattern, files, budget);
  };
}

async function nativeGrep(
  rgPath: string,
  ctx: ToolContext,
  pattern: string,
  files: string[],
  budget: GrepBudget,
): Promise<GrepMatch[] | undefined> {
  ctx.abortSignal?.throwIfAborted();
  const batch = new GrepBatch(budget);
  const execution = execa(
    rgPath,
    [
      "--no-config",
      "--json",
      "--ignore-case",
      "--no-mmap",
      "--no-ignore",
      "--hidden",
      "--threads=1",
      "--max-depth=0",
      `--max-filesize=${String(MAX_GREP_FILE_BYTES)}`,
      `--max-count=${String(batch.probeCount)}`,
      "--regexp",
      pattern,
      "--",
      ...(files.length ? files : ["-"]),
    ],
    {
      cwd: ctx.cwd,
      stdin: "ignore",
      buffer: false,
      reject: false,
      timeout: GREP_TIMEOUT_MS,
      cancelSignal: ctx.abortSignal,
      killDescendants: true,
    },
  );

  const child = execution.nodeChildProcess;
  let stderr = "";
  child.stderr?.on("data", (chunk: Buffer) => {
    stderr = takeUtf8Prefix(
      stderr + chunk.toString("utf8"),
      GREP_STDERR_MAX_BYTES,
    );
  });
  // Commit only complete batches. A broken executable can exit after emitting matches.
  let truncated = false;
  let pending: GrepMatch[] = [];
  let complete = false;
  if (child.stdout) {
    const reader = createInterface({
      input: child.stdout,
      crlfDelay: Infinity,
    });
    try {
      for await (const line of reader) {
        const message = RipgrepMessageSchema.parse(JSON.parse(line));
        if (message.type === "match") {
          pending.push(
            grepMatch(
              ctx.cwd,
              message.data.path,
              message.data.line_number,
              message.data.lines,
              MAX_MATCH_LINE_BYTES,
            ),
          );
        } else if (message.type === "end") {
          if (message.data.binary_offset === null) {
            for (const match of pending) {
              if (!batch.append(match)) {
                truncated = true;
                break;
              }
            }
          }
          pending = [];
          if (truncated) {
            execution.kill();
            break;
          }
        } else if (message.type === "summary") {
          complete = true;
        }
      }
    } catch {
      complete = false;
      execution.kill();
    } finally {
      reader.close();
    }
  }
  const result = await execution;
  ctx.abortSignal?.throwIfAborted();
  if (truncated) {
    return batch.matches;
  }
  if (result.timedOut) {
    throw new Error(GREP_TIMEOUT_ERROR);
  }
  if (complete && (result.exitCode === 0 || result.exitCode === 1)) {
    return batch.matches;
  }
  // ripgrep reports pattern and search errors with status 2, even before JSON output.
  if (result.exitCode === 2) {
    throw new Error(stderr.trim() || "ripgrep search failed");
  }
  log.debug(
    { rgPath, exitCode: result.exitCode, signal: result.signal },
    "ripgrep unavailable, trying next search backend",
  );
  return undefined;
}

async function javascriptGrep(
  ctx: ToolContext,
  pattern: string,
  files: string[],
  budget: GrepBudget,
): Promise<GrepMatch[]> {
  ctx.abortSignal?.throwIfAborted();
  const workerData: GrepWorkerData = {
    cwd: ctx.cwd,
    pattern,
    files,
    maxFileBytes: MAX_GREP_FILE_BYTES,
    budget,
    maxLineBytes: MAX_MATCH_LINE_BYTES,
  };
  const worker = new Worker(
    new URL(`./grep-worker${extname(import.meta.filename)}`, import.meta.url),
    { workerData, execArgv: [] },
  );
  const result = Promise.withResolvers<GrepMatch[]>();
  const cancel = () => {
    result.reject(ctx.abortSignal?.reason);
  };
  ctx.abortSignal?.addEventListener("abort", cancel, { once: true });
  const timer = setTimeout(() => {
    result.reject(new Error(GREP_TIMEOUT_ERROR));
  }, GREP_TIMEOUT_MS);
  worker.once("message", result.resolve);
  worker.once("error", result.reject);
  worker.once("exit", () => {
    result.reject(new Error("Grep worker exited without results"));
  });
  try {
    return await result.promise;
  } finally {
    clearTimeout(timer);
    ctx.abortSignal?.removeEventListener("abort", cancel);
    await worker.terminate();
  }
}
