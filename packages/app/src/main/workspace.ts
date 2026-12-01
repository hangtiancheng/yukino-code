import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import {
  watch,
  realpathSync,
  readFileSync,
  statSync,
  type FSWatcher,
} from "node:fs";
import { readdir, readFile, realpath, stat } from "node:fs/promises";
import { isAbsolute, relative, resolve, sep } from "node:path";
import { promisify } from "node:util";

import type {
  FileEntry,
  FileSnapshot,
  WorkspaceSnapshot,
} from "@shared/workspace-types";
import {
  canonicalPath,
  withFileMutationQueue,
  writeFileAtomically,
} from "@yukino.js/yukino";

const exec = promisify(execFile);
const watchIgnored = new Set([
  ".git",
  "node_modules",
  "dist",
  "out",
  ".next",
  "coverage",
  ".turbo",
]);
const maxBytes = 2 * 1024 * 1024;
const revision = (content: string): string =>
  createHash("sha256").update(content).digest("hex");

export class Workspace {
  private watcher: FSWatcher | null = null;
  private watchStarted = false;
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
    if (this.watchStarted) {
      return;
    }
    this.watchStarted = true;
    try {
      this.watcher = watch(
        this.cwd,
        { recursive: true },
        (_event, filename) => {
          if (!filename) {
            this.queueChange(null);
            return;
          }
          const path = filename.replaceAll("\\", "/");
          if (
            path === ".git" ||
            path === ".git/index" ||
            path === ".git/HEAD" ||
            path === ".git/info/exclude" ||
            path === ".git/config" ||
            path.startsWith(".git/refs/")
          ) {
            this.gitProbe = undefined;
            this.queueChange();
            return;
          }
          if (path === ".gitignore" || path.endsWith("/.gitignore")) {
            this.queueChange(null);
            return;
          }
          if (path.split("/").some((part) => watchIgnored.has(part))) {
            return;
          }
          this.queueChange(path);
        },
      );
      this.watcher.on("error", (error) => {
        this.onError?.(error);
        this.onChange(null);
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
    const requested = resolve(root, path);
    const lexical = relative(root, requested);
    if (
      lexical === ".." ||
      lexical.startsWith(`..${sep}`) ||
      isAbsolute(lexical)
    ) {
      throw new Error("Files must be inside the current project");
    }
    const target = await realpath(requested).catch((error: unknown) => {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") {
        throw error;
      }
      return canonicalPath(requested);
    });
    const rel = relative(root, target);
    if (rel === ".." || rel.startsWith(`..${sep}`) || isAbsolute(rel)) {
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

  captureBeforeEdit(path: string): void {
    const requested = resolve(this.cwd, path);
    const key = relative(this.cwd, requested).replaceAll("\\", "/");
    if (
      key === ".." ||
      key.startsWith("../") ||
      isAbsolute(key) ||
      this.baselines.has(key)
    ) {
      return;
    }
    try {
      const target = realpathSync(requested);
      const rel = relative(this.cwd, target);
      if (rel === ".." || rel.startsWith(`..${sep}`) || isAbsolute(rel)) {
        return;
      }
      const info = statSync(target);
      if (!info.isFile() || info.size > maxBytes) {
        return;
      }
      const bytes = readFileSync(target);
      if (!bytes.includes(0)) {
        this.baselines.set(
          key,
          new TextDecoder("utf-8", { fatal: true }).decode(bytes),
        );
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

  async capture(path: string): Promise<void> {
    try {
      const target = await this.safePath(path);
      const key = relative(this.cwd, target).replaceAll("\\", "/");
      if (!this.baselines.has(key)) {
        this.baselines.set(key, (await this.read(key)).content);
      }
    } catch {
      const key = relative(this.cwd, resolve(this.cwd, path)).replaceAll(
        "\\",
        "/",
      );
      if (
        !key.startsWith("../") &&
        !isAbsolute(key) &&
        !this.baselines.has(key)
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
    const content = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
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
          ["show", `HEAD:${prefix.trim()}${key}`],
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
    const target = await this.safePath(path);
    return withFileMutationQueue(target, async () => {
      const current = await this.read(path);
      if (current.deleted) {
        throw new Error("The file was deleted. Open another file.");
      }
      if (current.revision !== expectedRevision) {
        throw new Error(
          "The file was modified by the agent or another program. Review the disk version before saving.",
        );
      }
      if (!this.baselines.has(current.path)) {
        this.baselines.set(current.path, current.baseline);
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
    this.watcher?.close();
    if (this.timer) {
      clearTimeout(this.timer);
    }
  }
}
