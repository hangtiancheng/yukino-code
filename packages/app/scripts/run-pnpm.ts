import { execa } from "execa";

export async function runPnpm(args: string[], cwd: URL) {
  const cli = process.env.npm_execpath;
  if (!cli) {
    throw new Error("Run this command through a pnpm package script");
  }

  const isNodeScript = /\.[cm]?js$/u.test(cli);
  const command = isNodeScript ? process.execPath : cli;
  const commandArgs = isNodeScript ? [cli, ...args] : args;
  await execa(command, commandArgs, { cwd, stdio: "inherit" });
}
