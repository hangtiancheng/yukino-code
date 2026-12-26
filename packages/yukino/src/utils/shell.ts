import { accessSync, constants, statSync } from "node:fs";
import { delimiter, isAbsolute, join } from "node:path";

export function findShell(name: "bash" | "sh"): string | undefined {
  const windows = process.platform === "win32";
  const path = process.env.PATH ?? (windows ? "" : "/usr/bin:/bin");
  for (const dir of path.split(delimiter)) {
    if (!isAbsolute(dir)) {
      continue;
    }
    const executable = join(dir, windows ? `${name}.exe` : name);
    try {
      accessSync(executable, constants.X_OK);
      if (statSync(executable).isFile()) {
        return executable;
      }
    } catch {
      continue;
    }
  }
  return undefined;
}

export function defaultShell(): string {
  return process.platform === "win32" ? "bash" : (findShell("bash") ?? "sh");
}
