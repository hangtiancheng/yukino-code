import { constants } from "node:fs";
import { access, realpath, stat } from "node:fs/promises";

import { i18n, type ErrorKey } from "@shared/i18n";

export class ProjectError extends Error {
  constructor(
    readonly key: ErrorKey,
    readonly path: string,
    options?: ErrorOptions,
  ) {
    super(i18n.t(`errors.${key}`), options);
  }
}

export async function resolveProject(path: string): Promise<string> {
  try {
    const canonical = await realpath(path);
    if (!(await stat(canonical)).isDirectory()) {
      throw new ProjectError("notDirectory", path);
    }
    await access(canonical, constants.R_OK | constants.X_OK);
    return canonical;
  } catch (error) {
    if (error instanceof ProjectError) {
      throw error;
    }
    const code = (error as NodeJS.ErrnoException).code;
    throw new ProjectError(
      code === "ENOENT" || code === "ENOTDIR"
        ? "missingProject"
        : code === "EACCES" || code === "EPERM"
          ? "deniedProject"
          : "openProject",
      path,
      { cause: error },
    );
  }
}
