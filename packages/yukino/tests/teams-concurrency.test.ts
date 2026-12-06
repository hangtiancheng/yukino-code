import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { FileHistory } from "@/file-history/index.js";
import { sessionPath } from "@/storage/index.js";
import { FileMailbox } from "@/teams/file-mailbox.js";
import { SharedTaskStore } from "@/teams/shared-task.js";

const tempDirs: string[] = [];

function makeTempDir(): string {
  const dir = mkdtempSync(join(tmpdir(), "yukino-conc-"));
  tempDirs.push(dir);
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop();
    if (dir) {
      rmSync(dir, { recursive: true, force: true });
    }
  }
});

describe("SharedTaskStore cross-instance writes", () => {
  it("creation reloads under the lock so a stale in-memory counter cannot collide", () => {
    const dir = makeTempDir();
    const path = join(dir, "team");
    const a = new SharedTaskStore(path);
    const b = new SharedTaskStore(path);

    const first = a.write({ todos: [{ subject: "first" }] }).slice(-1)[0];
    expect(first.id).toBe("1");

    // b was constructed before a's write, so its in-memory nextId is still
    // 1. Without the in-lock reload it would reuse id "1" and its save would
    // drop a's task entirely.
    const second = b.write({ todos: [{ subject: "second" }] }).slice(-1)[0];
    expect(second.id).toBe("2");

    const tasks = new SharedTaskStore(path).listTasks();
    expect(tasks.map((t) => t.subject).sort()).toEqual(["first", "second"]);
  });

  it("incremental writing reloads under the lock so it cannot resurrect a dropped task list", () => {
    const dir = makeTempDir();
    const path = join(dir, "team");
    const a = new SharedTaskStore(path);
    const b = new SharedTaskStore(path);

    a.write({ todos: [{ subject: "first" }] });
    b.write({ todos: [{ subject: "second" }] });

    // a's in-memory task list only knows about "first"; without the in-lock
    // reload its save would wipe "second".
    const updated = a
      .write({ todos: [{ id: "2", ...{ status: "completed" } }] })
      .find((task) => task.id === "2");
    expect(updated?.status).toBe("completed");

    const tasks = new SharedTaskStore(path).listTasks();
    expect(tasks).toHaveLength(2);
    expect(tasks.find((t) => t.id === "2")?.status).toBe("completed");
  });
});

describe("FileMailbox consumption", () => {
  it("leaves unmatched messages unread across instances", () => {
    const dir = makeTempDir();
    const mailbox = new FileMailbox(dir, "leader");
    mailbox.sendSync("ann", "first");
    mailbox.sendSync("bob", "reply");
    expect(
      mailbox.receiveMatchingSync((message) => message.from === "bob"),
    ).toMatchObject([{ text: "reply", read: true }]);
    const peer = new FileMailbox(dir, "leader");
    expect(peer.unreadCount()).toBe(1);
    expect(peer.receiveSync()).toMatchObject([{ text: "first", read: true }]);
    expect(mailbox.receiveSync()).toEqual([]);
  });
});

describe("FileHistory snapshot sequencing", () => {
  it("preserves branch backups beyond the former cap without reusing names", () => {
    const baseDir = makeTempDir();
    const sessionId = "seq-test";
    const fh = new FileHistory(sessionId);
    const file = join(baseDir, "f.txt");
    writeFileSync(file, "content-0");
    fh.trackEdit(file);

    for (let i = 0; i < 101; i++) {
      fh.makeSnapshot(`entry-${String(i)}`, `s${String(i)}`);
      writeFileSync(file, `content-${String(i + 1)}`);
    }

    const afterCap = fh.getSnapshots();
    expect(afterCap.length).toBe(101);

    writeFileSync(file, "content-101");
    fh.makeSnapshot("entry-latest", "after-cap");
    const snaps = fh.getSnapshots();
    const newest = snaps[snaps.length - 1];
    const prev = snaps[snaps.length - 2];
    const newestBackup = newest.backups[file];
    const previousBackup = prev.backups[file];
    expect(newestBackup?.state).toBe("existing");
    expect(previousBackup?.state).toBe("existing");
    if (newestBackup?.state !== "existing") {
      throw new Error("expected newest file-history backup to exist");
    }
    if (previousBackup?.state !== "existing") {
      throw new Error("expected previous file-history backup to exist");
    }
    expect(readFileSync(newestBackup.backupPath, "utf-8")).toBe("content-101");
    expect(readFileSync(previousBackup.backupPath, "utf-8")).toBe(
      "content-100",
    );

    const sessionDir = sessionPath(sessionId, "file-history");
    const backupCount = readdirSync(sessionDir).filter((f) =>
      f.includes("@s"),
    ).length;
    expect(backupCount).toBe(102);
    fh.rewind(fh.getSnapshots()[0].id);
    expect(readFileSync(file, "utf8")).toBe("content-0");
    fh.rewind(fh.getSnapshots().slice(-1)[0].id);
    expect(readFileSync(file, "utf8")).toBe("content-101");
  });
});
