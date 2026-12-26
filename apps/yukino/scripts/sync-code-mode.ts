import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";

import { format } from "prettier";
import { tsImport } from "tsx/esm/api";
import { z } from "zod";

import { root, syncFile } from "./generated-file.ts";

const pkg = join(root, "packages/yukino");
const sdk = createRequire(join(pkg, "package.json"));
const { dependencies } = z
  .object({ dependencies: z.object({ "quickjs-wasi": z.string() }) })
  .parse(sdk("./package.json"));
const expected = dependencies["quickjs-wasi"];
const installed = z
  .object({ version: z.string() })
  .parse(sdk("quickjs-wasi/package.json"));
if (installed.version !== expected) {
  throw new Error(
    `Expected quickjs-wasi@${expected}, found ${installed.version}. Run pnpm install --frozen-lockfile`,
  );
}
syncFile("wasm", readFileSync(sdk.resolve("quickjs-wasi/quickjs.wasm")));

for (const [module, name, output] of [
  ["code-mode", "CODE_MODE_PRELUDE_SOURCE", "prelude"],
  ["workflow", "WORKFLOW_PRELUDE_SOURCE", "workflow"],
] as const) {
  const snippets: unknown = await tsImport(
    `../../../packages/yukino/src/${module}/snippets.ts`,
    { parentURL: import.meta.url, tsconfig: join(pkg, "tsconfig.json") },
  );
  const source = z.object({ [name]: z.string().min(1) }).parse(snippets);
  syncFile(output, await format(source[name], { parser: "babel" }));
}
