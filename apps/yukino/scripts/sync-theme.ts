import { readFileSync, writeFileSync } from "node:fs";

import { PALETTES } from "../../../packages/yukino/src/theme/palettes.ts";

const file = new URL("../internal/ui/palettes.json", import.meta.url);
const body = JSON.stringify(PALETTES, null, 2) + "\n";
if (process.argv.includes("--check")) {
  if (readFileSync(file, "utf8") !== body) {
    throw new Error("Run go generate ./apps/yukino/internal/ui");
  }
} else {
  writeFileSync(file, body);
}
