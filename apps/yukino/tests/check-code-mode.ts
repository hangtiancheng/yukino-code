import { fork } from "node:child_process";
import { once } from "node:events";
import { fileURLToPath } from "node:url";

import { z } from "zod";

const [path, counter, phase] = z
  .tuple([z.string(), z.string(), z.enum(["recorded", "unknown", "resume"])])
  .parse(process.argv.slice(2));
const child = fork(
  fileURLToPath(
    new URL(
      "../../../packages/yukino/tests/fixtures/code-mode-process.ts",
      import.meta.url,
    ),
  ),
  [path, counter, phase],
  { execArgv: ["--import", "tsx"], timeout: 30_000 },
);
const exit = once(child, "exit");
try {
  const message: unknown[] = await Promise.race([
    once(child, "message"),
    exit.then(() => {
      throw new Error("Code Mode fixture exited before reporting");
    }),
  ]);
  const raw = message[0];
  if (phase === "resume") {
    const { result } = z
      .object({
        result: z.object({ isError: z.boolean(), output: z.string() }),
      })
      .parse(raw);
    process.stdout.write(JSON.stringify(result));
  } else {
    z.object({ stage: z.literal(phase) }).parse(raw);
    child.kill("SIGKILL");
  }
  await exit;
} finally {
  if (child.exitCode === null && child.signalCode === null) {
    child.kill("SIGKILL");
  }
}
