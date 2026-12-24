import { readFileSync, writeFileSync } from "node:fs";

import { format } from "prettier";

for (const [module, name, output] of [
  ["code-mode", "CODE_MODE", "prelude"],
  ["workflow", "WORKFLOW", "workflow"],
]) {
  const source = readFileSync(
    new URL(
      `../../../packages/yukino/src/${module}/snippets.ts`,
      import.meta.url,
    ),
    "utf8",
  );
  const marker = name + "_PRELUDE_SOURCE = String.raw`";
  const start = source.indexOf(marker);
  const end = source.indexOf("`;", start + marker.length);
  if (start < 0 || end < 0) {
    throw new Error(`Cannot extract ${module} prelude`);
  }
  const file = new URL(`../internal/js_vm/${output}.js`, import.meta.url);
  const body = await format(source.slice(start + marker.length, end), {
    parser: "babel",
  });
  if (process.argv.includes("--check")) {
    if (readFileSync(file, "utf8") !== body) {
      throw new Error("Run go generate ./apps/yukino/internal/js_vm");
    }
  } else {
    writeFileSync(file, body);
  }
}
