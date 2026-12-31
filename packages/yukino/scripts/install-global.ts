import { rm } from "node:fs/promises";

import { execa } from "execa";

const { stdout: archive } = await execa("npm", ["pack", "--silent"]);
try {
  await execa(
    "npm",
    [
      "install",
      "-g",
      `./${archive}`,
      "--registry=https://registry.npmjs.org/",
      "--allow-scripts=protobufjs",
    ],
    { stdio: "inherit" },
  );
} finally {
  await rm(archive);
}
