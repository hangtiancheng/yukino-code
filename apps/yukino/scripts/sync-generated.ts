import { execFileSync } from "node:child_process";
import { mkdtempDisposable, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parseArgs } from "node:util";

import { valid } from "semver";
import { z } from "zod";

import { root, syncFile } from "./generated-file.ts";

const {
  values: { check },
} = parseArgs({ options: { check: { type: "boolean" } } });
const manifest = "packages/yukino/package.json";
const { version } = z
  .object({ version: z.string() })
  .parse(JSON.parse(await readFile(join(root, manifest), "utf8")));
if (!/^\d/.test(version) || !valid(version) || version.trim() !== version) {
  throw new Error(`Expected an unprefixed semantic version in ${manifest}`);
}
syncFile("version", `${version}\n`);
await import("./sync-code-mode.ts");
await import("./sync-theme.ts");

await using scratch = await mkdtempDisposable(
  join(tmpdir(), "yukino-generate-"),
);
function run(pkg: "mcp" | "yukino", script: string): Buffer {
  return execFileSync(
    process.execPath,
    ["--import", "tsx", script, ...(check ? ["--check"] : [])],
    {
      cwd: root,
      env: {
        ...process.env,
        TSX_TSCONFIG_PATH: join(root, "packages", pkg, "tsconfig.json"),
        HOME: scratch.path,
        USERPROFILE: scratch.path,
        TMPDIR: scratch.path,
        TEMP: scratch.path,
        TMP: scratch.path,
      },
      stdio: ["ignore", "pipe", "inherit"],
    },
  );
}
for (const script of ["generate-host-failures", "sync-references"]) {
  process.stdout.write(run("yukino", `apps/yukino/scripts/${script}.ts`));
}
syncFile(
  "settings",
  await readFile(join(root, "packages/mcp/src/shared/settings.json")),
);
syncFile("contracts", run("mcp", "packages/mcp/scripts/go-contracts.ts"));
