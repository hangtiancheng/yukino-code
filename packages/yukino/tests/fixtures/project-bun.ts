import assert from "node:assert/strict";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { AppConfigSchema } from "@/config/index.js";
import { resolveProjectConfig } from "@/project/index.js";

const cwd = mkdtempSync(join(tmpdir(), "yukino-bun-"));
try {
  const extensions = join(cwd, ".yukino", "extensions");
  mkdirSync(extensions, { recursive: true });
  writeFileSync(
    join(cwd, ".yukino", "config.yaml"),
    "extensions: [{name: demo, path: extensions/demo.mjs}]",
  );
  const output = join(cwd, "activated");
  writeFileSync(
    join(extensions, "demo.mjs"),
    `import { writeFileSync } from "node:fs";
       import { value } from "./value.mjs";
       export function activate() {
         writeFileSync(${JSON.stringify(output)}, value);
         return () => {};
       }`,
  );
  const config = AppConfigSchema.parse({ providers: [] });
  for (const value of ["first", "second"]) {
    writeFileSync(
      join(extensions, "value.mjs"),
      `export const value = ${JSON.stringify(value)};`,
    );
    const { project } = await resolveProjectConfig(cwd, config, {
      trust: "once",
    });
    try {
      await project.loadExtensions({
        registerMcpServer: () => undefined,
        unregisterMcpServer: () => undefined,
      });
      assert.equal(readFileSync(output, "utf8"), value);
    } finally {
      await project.dispose();
    }
  }
} finally {
  rmSync(cwd, { recursive: true, force: true });
}
