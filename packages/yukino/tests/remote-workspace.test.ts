import { mkdtemp, rm, readFile, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, expect, it } from "vitest";

import {
  ClientMessageSchema,
  isServerMessage,
  type WorkspaceRequest,
} from "@/remote/protocol.js";
import { workspaceRequest } from "@/remote/workspace.js";

let root: string;
beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "workspace-"));
});
afterEach(async () => {
  await rm(root, { recursive: true, force: true });
});

async function run(data: WorkspaceRequest) {
  ClientMessageSchema.parse({ type: "workspace_request", data });
  const result = await workspaceRequest(root, data);
  expect(
    isServerMessage({
      type: "workspace_response",
      data: { requestId: data.requestId, result },
    }),
  ).toBe(true);
  return result;
}
const file = { requestId: "1", path: "note.md" };
const create = {
  ...file,
  op: "save",
  version: "",
  content: "snow 雪\r\n",
} as const;
it("lists, creates, reads and rejects concurrent overwrites", async () => {
  const saved = await run(create);
  expect(saved.op).toBe("save");
  expect(await run(create)).toMatchObject({ op: "error" });
  expect(await run({ ...file, op: "list", path: "" })).toEqual({
    op: "list",
    entries: [{ name: file.path, directory: false }],
  });
  const read = await run({ ...file, op: "read" });
  expect(read).toMatchObject({ ...saved, op: "read", content: create.content });
  if (read.op !== "read") {
    throw new Error("Read failed");
  }
  const update = { ...create, version: read.version, content: "" };
  const replies = await Promise.all([run(update), run(update)]);
  expect(replies.map((r) => r.op).sort()).toEqual(["error", "save"]);
  expect((await run(update)).op).toBe("error");
  expect(await readFile(join(root, file.path), "utf8")).toBe("");
});
it("rejects malformed operations, unsafe paths and non-text files", async () => {
  expect(
    ClientMessageSchema.safeParse({
      type: "workspace_request",
      data: { ...file, op: "save", content: "" },
    }).success,
  ).toBe(false);
  await symlink(tmpdir(), join(root, "link"), "junction");
  for (const path of [
    "../escape",
    "/root",
    "C:/temp",
    "a//b",
    "a/./b",
    "a\\b",
    "link/out",
  ]) {
    expect((await run({ ...create, path })).op).toBe("error");
  }
  for (const data of [
    Buffer.from([255]),
    Buffer.from([0]),
    Buffer.alloc(512 * 1024 + 1, 97),
  ]) {
    await writeFile(join(root, file.path), data);
    expect((await run({ ...file, op: "read" })).op).toBe("error");
  }
});
