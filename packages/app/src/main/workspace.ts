import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { realpathSync, readFileSync, statSync } from "node:fs";
import { readdir, readFile, realpath, stat } from "node:fs/promises";
import { relative, resolve, sep } from "node:path";
import { promisify } from "node:util";

import type {
  FileEntry,
  FileSnapshot,
  WorkspaceSnapshot,
} from "@shared/workspace-types";
import {
  canonicalPath,
  isPathWithin,
  withFileMutationQueue,
  writeFileAtomically,
} from "@yukino.js/yukino";
import { watch, type FSWatcher } from "chokidar";

const exec = promisify(execFile);
const watchIgnored = new Set([
  "node_modules",
  "dist",
  "out",
  ".next",
  "coverage",
  ".turbo",
]);
const maxBytes = 2 * 1024 * 1024;
const utf8 = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
const revision = (content: string): string =>
  createHash("sha256").update(content).digest("hex");

export class Workspace {
  private watcher: FSWatcher | null = null;
  private disposed = false;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private pendingPaths = new Set<string>();
  private fullRefresh = false;
  private baselines = new Map<string, string>();
  private gitProbe: Promise<boolean> | undefined;

  readonly cwd: string;
  constructor(
    cwd: string,
    private readonly onChange: (paths: string[] | null) => void,
    private readonly beforeWrite?: (path: string) => void,
    private readonly onError?: (error: unknown) => void,
  ) {
    this.cwd = realpathSync(cwd);
  }

  start(): void {
    if (this.watcher || this.disposed) {
      return;
    }
    try {
      const watcher = watch(this.cwd, {
        ignoreInitial: true,
        followSymlinks: false,
        ignored: (file) => {
          const parts = relative(this.cwd, file).split(sep);
          if (parts[0] === ".git") {
            return (
              parts.length > 1 &&
              ![
                "HEAD",
                "index",
                "config",
                "info",
                "refs",
                "packed-refs",
              ].includes(parts[1])
            );
          }
          return parts.some(
            (part) => part === ".git" || watchIgnored.has(part),
          );
        },
      });
      this.watcher = watcher;
      watcher.on("all", (_event, filename) => {
        if (this.disposed) {
          return;
        }
        const path = relative(this.cwd, filename).split(sep).join("/");
        if (
          !path ||
          path === ".git" ||
          path.startsWith(".git/") ||
          path === ".gitignore" ||
          path.endsWith("/.gitignore")
        ) {
          this.gitProbe = undefined;
          this.queueChange(null);
        } else {
          this.queueChange(path);
        }
      });
      watcher.on("error", (error) => {
        if (!this.disposed) {
          this.onError?.(error);
          this.queueChange(null);
        }
      });
    } catch (error) {
      this.onError?.(error);
      this.onChange(null);
    }
  }

  refreshGitRepo(): Promise<boolean> {
    this.gitProbe = exec("git", ["rev-parse", "--is-inside-work-tree"], {
      cwd: this.cwd,
    }).then(
      ({ stdout }) => stdout.trim() === "true",
      () => false,
    );
    return this.gitProbe;
  }

  isGitRepo(): Promise<boolean> {
    return this.gitProbe ?? this.refreshGitRepo();
  }

  private queueChange(path?: string | null): void {
    if (this.disposed) {
      return;
    }
    if (path === null || this.pendingPaths.size >= 256) {
      this.fullRefresh = true;
      this.pendingPaths.clear();
    } else if (path !== undefined && !this.fullRefresh) {
      this.pendingPaths.delete(path);
      this.pendingPaths.add(path);
    }
    this.timer ??= setTimeout(() => {
      const paths = this.fullRefresh ? null : [...this.pendingPaths];
      this.pendingPaths.clear();
      this.timer = null;
      this.fullRefresh = false;
      this.onChange(paths);
    }, 180);
  }

  private async safePath(path: string): Promise<string> {
    if (typeof path !== "string" || path.includes("\0")) {
      throw new Error("Invalid file path");
    }
    const root = await realpath(this.cwd);
    if (root !== this.cwd) {
      throw new Error("The project folder changed. Open it again.");
    }
    const requested = resolve(root, path);
    if (!isPathWithin(root, requested)) {
      throw new Error("Files must be inside the current project");
    }
    const target = await realpath(requested).catch((error: unknown) => {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") {
        throw error;
      }
      return canonicalPath(requested);
    });
    if (!isPathWithin(root, target)) {
      throw new Error("Files must be inside the current project");
    }
    return target;
  }

  async list(path = ""): Promise<FileEntry[]> {
    const target = await this.safePath(path);
    const entries = (await readdir(target, { withFileTypes: true })).filter(
      (entry) => entry.name !== ".git" && !entry.isSymbolicLink(),
    );
    const names = entries.map(
      (entry) => `./${entry.name}${entry.isDirectory() ? "/" : ""}`,
    );
    const ignored =
      names.length && (await this.isGitRepo())
        ? await this.checkIgnored(target, names)
        : new Set<string>();
    return entries
      .map((entry, index) => ({
        path: relative(this.cwd, resolve(target, entry.name))
          .split(sep)
          .join("/"),
        name: entry.name,
        directory: entry.isDirectory(),
        gitIgnored: ignored.has(names[index]),
      }))
      .sort(
        (a, b) =>
          Number(b.directory) - Number(a.directory) ||
          a.name.localeCompare(b.name),
      );
  }

  private async checkIgnored(
    cwd: string,
    names: string[],
  ): Promise<Set<string>> {
    const input = `${names.join("\0")}\0`;
    const check = exec("git", ["check-ignore", "-z", "--stdin"], {
      cwd,
      maxBuffer: Math.max(maxBytes, Buffer.byteLength(input)),
    });
    check.child.stdin?.on("error", () => undefined).end(input);
    try {
      const { stdout } = await check;
      return new Set(stdout.split("\0"));
    } catch (error) {
      if ((error as { code?: unknown }).code !== 1) {
        this.onError?.(error);
      }
      return new Set();
    }
  }

  projectFilePath(path: string): string | undefined {
    try {
      const target = canonicalPath(resolve(this.cwd, path));
      const key = relative(this.cwd, target);
      if (key && isPathWithin(this.cwd, target)) {
        return key.split(sep).join("/");
      }
    } catch {
      return undefined;
    }
    return undefined;
  }

  captureBeforeEdit(path: string): void {
    const key = this.projectFilePath(path);
    if (key === undefined || this.baselines.has(key)) {
      return;
    }
    try {
      const target = resolve(this.cwd, key);
      const info = statSync(target);
      if (!info.isFile() || info.size > maxBytes) {
        return;
      }
      const bytes = readFileSync(target);
      if (!bytes.includes(0)) {
        this.baselines.set(key, utf8.decode(bytes));
      }
    } catch (error) {
      if (
        error instanceof Error &&
        "code" in error &&
        error.code === "ENOENT"
      ) {
        this.baselines.set(key, "");
      }
    }
  }

  async selectedFilePath(path: string): Promise<string> {
    const target = await this.safePath(await realpath(path));
    return relative(this.cwd, target).split(sep).join("/");
  }

  private async readText(
    path: string,
  ): Promise<Pick<FileSnapshot, "path" | "content" | "deleted">> {
    const target = await this.safePath(path);
    let deleted = false;
    const info = await stat(target).catch((error: unknown) => {
      if (
        error instanceof Error &&
        "code" in error &&
        error.code === "ENOENT"
      ) {
        deleted = true;
        return null;
      }
      throw error;
    });
    if (info && !info.isFile()) {
      throw new Error("Select a file");
    }
    if (info && info.size > maxBytes) {
      throw new Error("The file exceeds 2 MB. Open it in an external editor.");
    }
    const bytes = deleted ? Buffer.from("") : await readFile(target);
    if (bytes.includes(0)) {
      throw new Error("This file is binary and cannot be opened as text");
    }
    const content = utf8.decode(bytes);
    return {
      path: relative(this.cwd, target).split(sep).join("/"),
      content,
      deleted,
    };
  }

  async read(path: string): Promise<FileSnapshot> {
    const { path: key, content, deleted } = await this.readText(path);
    let baseline = this.baselines.get(key);
    if (baseline === undefined && (await this.isGitRepo())) {
      try {
        const { stdout: prefix } = await exec(
          "git",
          ["rev-parse", "--show-prefix"],
          { cwd: this.cwd },
        );
        const { stdout } = await exec(
          "git",
          ["show", `HEAD:${prefix.trimEnd()}${key}`],
          { cwd: this.cwd, maxBuffer: maxBytes },
        );
        baseline = stdout;
      } catch {
        // Untracked files and repositories without a commit have no Git baseline.
      }
    }
    if (baseline === undefined) {
      if (deleted) {
        throw new Error("The file no longer exists");
      }
      baseline = content;
    }
    if (!this.baselines.has(key)) {
      this.baselines.set(key, baseline);
    }
    return {
      path: key,
      content,
      baseline,
      revision: deleted ? "missing" : revision(content),
      deleted,
    };
  }

  async save(
    path: string,
    content: string,
    expectedRevision: string,
  ): Promise<FileSnapshot> {
    if (typeof content !== "string" || Buffer.byteLength(content) > maxBytes) {
      throw new Error("File contents exceed 2 MB");
    }
    if (content.includes("\0") || !content.isWellFormed()) {
      throw new Error("File contents must be valid UTF-8 text");
    }
    const target = await this.safePath(path);
    return withFileMutationQueue(target, async () => {
      const current = await this.read(path);
      if (current.deleted) {
        throw new Error("The file was deleted. Open another file.");
      }
      if (
        current.revision !== expectedRevision ||
        resolve(this.cwd, current.path) !== target
      ) {
        throw new Error(
          "The file was modified by the agent or another program. Review the disk version before saving.",
        );
      }
      this.beforeWrite?.(target);
      await writeFileAtomically(target, content);
      this.queueChange(current.path);
      return this.read(path);
    });
  }

  async snapshot(): Promise<WorkspaceSnapshot> {
    try {
      const [{ stdout }, { stdout: prefix }] = await Promise.all([
        exec(
          "git",
          [
            "--no-optional-locks",
            "status",
            "--porcelain=v1",
            "-z",
            "--branch",
            "--untracked-files=normal",
            "--",
            ".",
          ],
          {
            cwd: this.cwd,
            maxBuffer: 4 * maxBytes,
            env: { ...process.env, LC_ALL: "C" },
          },
        ),
        exec("git", ["rev-parse", "--show-prefix"], { cwd: this.cwd }),
      ]);
      const records = stdout.split("\0");
      const branchHeader = records[0].slice(3);
      const branch =
        branchHeader === "HEAD (no branch)"
          ? "detached"
          : branchHeader.replace(/^No commits yet on /u, "").split("...")[0];
      const projectPrefix = prefix.trimEnd();
      const changes: WorkspaceSnapshot["changes"] = [];
      for (let index = 1; index < records.length; index++) {
        const record = records[index];
        if (!record) {
          continue;
        }
        const status = record.slice(0, 2).trim();
        const repoPath = record.slice(3);
        const path =
          projectPrefix && repoPath.startsWith(projectPrefix)
            ? repoPath.slice(projectPrefix.length)
            : repoPath;
        changes.push({ path, status });
        if (status.includes("R") || status.includes("C")) {
          index++;
        }
      }
      return { cwd: this.cwd, branch: branch || "detached", changes };
    } catch {
      return {
        cwd: this.cwd,
        branch: null,
        changes: [],
      };
    }
  }

  dispose(): void {
    this.disposed = true;
    void this.watcher?.close().catch((error: unknown) => this.onError?.(error));
    this.watcher = null;
    if (this.timer) {
      clearTimeout(this.timer);
    }
  }
}
