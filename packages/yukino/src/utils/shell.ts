import { accessSync, constants, statSync } from "node:fs";
import { delimiter, isAbsolute, join } from "node:path";

export function defaultShell(): string {
  if (process.platform === "win32") {
    return "bash";
  }
  for (const dir of (process.env.PATH ?? "/usr/bin:/bin").split(delimiter)) {
    if (!isAbsolute(dir)) {
      continue;
    }
    const bash = join(dir, "bash");
    try {
      accessSync(bash, constants.X_OK);
      if (statSync(bash).isFile()) {
        return bash;
      }
    } catch {
      continue;
    }
  }
  return "sh";
}
