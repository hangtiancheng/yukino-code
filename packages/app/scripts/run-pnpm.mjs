import { spawn } from "node:child_process";

export function runPnpm(args, cwd) {
  const cli = process.env.npm_execpath;
  if (!cli) {
    throw new Error("Run this command through a pnpm package script");
  }

  const isNodeScript = /\.[cm]?js$/u.test(cli);
  const command = isNodeScript ? process.execPath : cli;
  const commandArgs = isNodeScript ? [cli, ...args] : args;
  const child = spawn(command, commandArgs, { cwd, stdio: "inherit" });

  return new Promise((resolve, reject) => {
    child.once("error", reject);
    child.once("exit", (code, signal) => {
      if (code === 0) {
        resolve();
      } else {
        reject(new Error(`pnpm ${args[0]} exited with ${signal ?? code}`));
      }
    });
  });
}
