import { mkdtemp, rename, rm } from "node:fs/promises";
import { dirname, join } from "node:path";

import { runPnpm } from "./run-pnpm.mjs";

const workspace = new URL("../../../", import.meta.url);

export async function stageProductionDependencies(
  _config,
  buildPath,
  _electronVersion,
  platform,
  arch,
) {
  const output = await mkdtemp(join(dirname(buildPath), "yukino-deploy-"));
  try {
    await runPnpm(
      [
        "--filter",
        "@yukino.js/app",
        "deploy",
        output,
        "--prod",
        "--ignore-scripts",
        "--frozen-lockfile",
        "--prefer-offline",
        `--os=${platform}`,
        `--cpu=${arch}`,
      ],
      workspace,
    );
    await rename(join(output, "node_modules"), join(buildPath, "node_modules"));
  } finally {
    await rm(output, { recursive: true, force: true });
  }
}
