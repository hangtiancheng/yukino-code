import { isUtf8 } from "node:buffer";
import { createHash } from "node:crypto";
import { constants } from "node:fs";
import { lstat, open, opendir, realpath, writeFile } from "node:fs/promises";
import { join } from "node:path";

import {
  WORKSPACE_CONFLICT,
  WORKSPACE_DIRECTORY_LIMIT,
  WORKSPACE_FILE_LIMIT,
  WORKSPACE_INVALID,
  WORKSPACE_TEXT_ONLY,
  WORKSPACE_TOO_MANY,
  WORKSPACE_UNAVAILABLE,
} from "@/remote/constants.js";
import type { WorkspaceRequest, WorkspaceResult } from "@/remote/protocol.js";
import { writeFileAtomically } from "@/tools/atomic-write.js";

const writing = new Set<string>();
const failure = (message: string): WorkspaceResult => ({
  op: "error",
  message,
});
function version(content: string) {
  return createHash("sha256").update(content).digest("hex");
}

function validName(name: string) {
  return !!name && name !== "." && name !== ".." && !/[\\/:\0]/u.test(name);
}

export async function workspaceRequest(
  root: string,
  request: WorkspaceRequest,
): Promise<WorkspaceResult> {
  const { op, path } = request;
  const parts = path ? path.split("/") : [];
  if ((!path && op !== "list") || !parts.every(validName)) {
    return failure(WORKSPACE_INVALID);
  }
  try {
    let target = await realpath(root);
    for (const part of parts.slice(0, op === "list" ? undefined : -1)) {
      target = join(target, part);
      if (!(await lstat(target)).isDirectory()) {
        return failure(WORKSPACE_INVALID);
      }
    }
    if (op === "list") {
      const entries = [];
      for await (const entry of await opendir(target)) {
        if (
          (!entry.isDirectory() && !entry.isFile()) ||
          !validName(entry.name)
        ) {
          continue;
        }
        entries.push({ name: entry.name, directory: entry.isDirectory() });
        if (entries.length > WORKSPACE_DIRECTORY_LIMIT) {
          return failure(WORKSPACE_TOO_MANY);
        }
      }
      return { op, entries };
    }
    target = join(target, parts[parts.length - 1]);
    if (op === "save") {
      if (
        request.content.includes("\0") ||
        !request.content.isWellFormed() ||
        Buffer.byteLength(request.content) > WORKSPACE_FILE_LIMIT
      ) {
        return failure(WORKSPACE_TEXT_ONLY);
      }
      if (writing.has(target)) {
        return failure(WORKSPACE_CONFLICT);
      }
      writing.add(target);
    }
    try {
      if (op === "save" && !request.version) {
        await writeFile(target, request.content, { flag: "wx", mode: 0o600 });
        return { op, version: version(request.content) };
      }
      const stat = await lstat(target);
      if (!stat.isFile()) {
        return failure(WORKSPACE_INVALID);
      }
      if (stat.size > WORKSPACE_FILE_LIMIT) {
        return failure(WORKSPACE_TEXT_ONLY);
      }
      const handle = await open(
        target,
        constants.O_RDONLY | constants.O_NOFOLLOW,
      );
      let data: Buffer;
      try {
        const opened = await handle.stat();
        if (opened.dev !== stat.dev || opened.ino !== stat.ino) {
          return failure(WORKSPACE_CONFLICT);
        }
        data = Buffer.alloc(stat.size + 1);
        const { bytesRead } = await handle.read(data);
        if (bytesRead !== stat.size) {
          return failure(WORKSPACE_CONFLICT);
        }
        data = data.subarray(0, bytesRead);
      } finally {
        await handle.close();
      }
      if (!isUtf8(data) || data.includes(0)) {
        return failure(WORKSPACE_TEXT_ONLY);
      }
      const content = data.toString();
      const current = version(content);
      if (op === "read") {
        return { op, content, version: current };
      }
      if (request.version !== current) {
        return failure(WORKSPACE_CONFLICT);
      }
      await writeFileAtomically(target, request.content);
      return { op, version: version(request.content) };
    } finally {
      if (op === "save") {
        writing.delete(target);
      }
    }
  } catch (error) {
    return failure(
      error instanceof Error && "code" in error && error.code === "EEXIST"
        ? WORKSPACE_CONFLICT
        : WORKSPACE_UNAVAILABLE,
    );
  }
}
