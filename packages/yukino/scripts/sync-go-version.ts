import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";

import { valid } from "semver";
import { z } from "zod";

const manifest = "packages/yukino/package.json";
const latest = "apps/yukino/LATEST";
const staged = execFileSync("git", ["show", `:${manifest}`], {
  encoding: "utf8",
});
const { version } = z.object({ version: z.string() }).parse(JSON.parse(staged));
if (!/^\d/.test(version) || !valid(version) || version.trim() !== version) {
  throw new Error(`Expected an unprefixed semantic version in ${manifest}`);
}

const contents = `${version}\n`;
if (!existsSync(latest) || readFileSync(latest, "utf8") !== contents) {
  writeFileSync(latest, contents);
}
execFileSync("git", ["add", "--", latest]);
