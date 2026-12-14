import { execFileSync } from "node:child_process";
import {
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync as createTempDir,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import { afterEach, describe, it, expect } from "vitest";

import { MAX_RESOURCE_BYTES } from "@/project/constants.js";
import { discoverProject } from "@/project/discovery.js";
import {
  yukinoPath,
  projectKey,
  projectPath,
  getSessionsDir,
  sessionPath,
} from "@/storage/index.js";
import { createAgentWorktree } from "@/worktree/index.js";

const tempDirs = new Set<string>();

function mkdtempSync(prefix: string): string {
  const directory = createTempDir(prefix);
  tempDirs.add(directory);
  return directory;
}

afterEach(() => {
  for (const directory of tempDirs) {
    rmSync(directory, { recursive: true, force: true });
  }
  tempDirs.clear();
});

function runGit(repo: string, args: string[]): void {
  const emptyConfig = join(repo, ".empty-gitconfig");
  writeFileSync(emptyConfig, "");
  execFileSync("git", args, {
    cwd: repo,
    env: {
      ...process.env,
      GIT_CONFIG_GLOBAL: emptyConfig,
      GIT_CONFIG_NOSYSTEM: "1",
    },
    stdio: "ignore",
  });
}

function initRepo(): string {
  // realpath: on macOS mkdtemp returns /var/... which is a symlink to
  // /private/var/...; git resolves it, so compare against the real path.
  const repo = realpathSync(mkdtempSync(join(tmpdir(), "yukino-wt-")));
  runGit(repo, ["init", "-q", "-b", "main"]);
  commit(repo);
  return repo;
}

function commit(repo: string): void {
  runGit(repo, [
    "-c",
    "user.email=t@test",
    "-c",
    "user.name=t",
    "-c",
    "commit.gpgsign=false",
    "commit",
    "-q",
    "--allow-empty",
    "-m",
    "test fixture",
  ]);
}

describe("global worktree storage", () => {
  it("resolves the repository from the delegated caller's cwd rather than the host process", async () => {
    const repo = initRepo();
    const nested = join(repo, "nested");
    mkdirSync(nested);
    const worktree = await createAgentWorktree("caller-cwd", undefined, nested);
    expect(worktree.gitRoot).toBe(repo);
    expect(worktree.path).toBe(
      yukinoPath("worktrees", projectKey(repo), "caller-cwd"),
    );
  });

  it("shares global prompts and copies standard project skills", async () => {
    const repo = initRepo();
    const templates = join(".agents", "skills", "demo", ".templates", "docs");
    mkdirSync(join(repo, templates), { recursive: true });
    writeFileSync(join(repo, templates, "example.txt"), "template\n");
    mkdirSync(yukinoPath("prompts"), { recursive: true });
    mkdirSync(projectPath(repo, "memory"), { recursive: true });
    writeFileSync(yukinoPath("prompts", "deploy.md"), "deploy\n");
    writeFileSync(projectPath(repo, "memory", "notes.md"), "note\n");
    mkdirSync(projectPath(repo), { recursive: true });
    writeFileSync(projectPath(repo, "permissions.yaml"), "rules: []\n");
    writeFileSync(
      join(repo, ".agents", "skills", "demo", "SKILL.md"),
      "demo\n",
    );

    const wt = await createAgentWorktree("copy-test", repo);

    expect(wt.path).toBe(
      yukinoPath("worktrees", projectKey(repo), "copy-test"),
    );
    expect(existsSync(projectPath(wt.path, "memory", "notes.md"))).toBe(false);
    expect(existsSync(join(wt.path, ".yukino"))).toBe(false);
    expect(existsSync(yukinoPath("prompts", "deploy.md"))).toBe(true);
    expect(
      existsSync(join(wt.path, ".agents", "skills", "demo", "SKILL.md")),
    ).toBe(true);
    expect(readFileSync(join(wt.path, templates, "example.txt"), "utf8")).toBe(
      "template\n",
    );
  });

  it("materializes linked project skills and skips broken or external links", async () => {
    const repo = initRepo();
    const target = join(repo, "node_modules", "example", "skills", "demo");
    const outside = mkdtempSync(join(tmpdir(), "outside-skill-"));
    mkdirSync(join(repo, ".agents", "skills"), { recursive: true });
    mkdirSync(target, { recursive: true });
    writeFileSync(join(target, "SKILL.md"), "demo\n");
    writeFileSync(join(outside, "SKILL.md"), "outside\n");
    symlinkSync(target, join(repo, ".agents", "skills", "demo"), "junction");
    symlinkSync(
      outside,
      join(repo, ".agents", "skills", "external"),
      "junction",
    );
    symlinkSync(
      join(repo, "missing"),
      join(repo, ".agents", "skills", "broken"),
      "junction",
    );

    const wt = await createAgentWorktree("linked-skill", repo);

    const copied = join(wt.path, ".agents", "skills", "demo");
    expect(lstatSync(copied).isSymbolicLink()).toBe(false);
    expect(readFileSync(join(copied, "SKILL.md"), "utf8")).toBe("demo\n");
    expect(existsSync(join(wt.path, ".agents", "skills", "external"))).toBe(
      false,
    );
    expect(existsSync(join(wt.path, ".agents", "skills", "broken"))).toBe(
      false,
    );
  });

  it.each([false, true])(
    "materializes a committed skill symlink (target checked out: %s)",
    async (trackedTarget) => {
      const repo = initRepo();
      const skills = join(".agents", "skills");
      const target = join("vendor", "demo");
      mkdirSync(join(repo, skills), { recursive: true });
      mkdirSync(join(repo, target), { recursive: true });
      const targetFile = join(target, "SKILL.md");
      writeFileSync(join(repo, targetFile), "committed version");
      symlinkSync("../../vendor/demo", join(repo, skills, "demo"), "dir");
      runGit(repo, ["add", "--", join(skills, "demo")]);
      if (trackedTarget) {
        runGit(repo, ["add", "--", targetFile]);
      }
      commit(repo);
      writeFileSync(join(repo, targetFile), "current version");
      mkdirSync(join(repo, skills, "z-other"));
      writeFileSync(join(repo, skills, "z-other", "SKILL.md"), "other skill");

      const wt = await createAgentWorktree("committed-link", repo);

      const copied = join(wt.path, skills, "demo");
      expect(lstatSync(copied).isDirectory()).toBe(true);
      expect(readFileSync(join(copied, "SKILL.md"), "utf8")).toBe(
        "current version",
      );
      expect(existsSync(join(wt.path, skills, "z-other", "SKILL.md"))).toBe(
        true,
      );
      if (trackedTarget) {
        expect(readFileSync(join(wt.path, targetFile), "utf8")).toBe(
          "committed version",
        );
      }
    },
  );

  it("materializes only the directories scanned at the linked skill source", async () => {
    const repo = initRepo();
    const skills = join(repo, ".agents", "skills");
    const target = join(repo, "vendor", "demo");
    const tracked = join("references", "deep", "notes.txt");
    const skipped = join("scratch", "deep", "oversized.txt");
    const shallow = join("scratch", "notes.txt");
    mkdirSync(skills, { recursive: true });
    mkdirSync(join(target, "references", "deep"), { recursive: true });
    mkdirSync(join(target, "scratch", "deep"), { recursive: true });
    writeFileSync(join(target, "SKILL.md"), "demo");
    writeFileSync(join(target, tracked), "tracked support");
    writeFileSync(join(target, shallow), "untracked support");
    writeFileSync(join(target, skipped), Buffer.alloc(MAX_RESOURCE_BYTES + 1));
    runGit(repo, ["add", "--", join(target, tracked)]);
    commit(repo);
    symlinkSync(target, join(skills, "demo"), "junction");

    const source = await discoverProject(repo);
    const wt = await createAgentWorktree("bounded-link", repo);
    const project = await discoverProject(wt.path);
    const materialized = join(wt.path, ".agents", "skills", "demo");

    const files = [tracked, shallow, "SKILL.md"];
    expect(source.manifest.map(({ path }) => path).sort()).toEqual(
      files.map((file) => join(target, file)).sort(),
    );
    expect(project.manifest.map(({ path }) => path).sort()).toEqual(
      files.map((file) => join(materialized, file)).sort(),
    );
    expect(existsSync(join(materialized, skipped))).toBe(false);
  });

  it.each([".agents", join(".agents", "skills")])(
    "skips a symlinked source directory at %s",
    async (symlinkPath) => {
      const repo = initRepo();
      const outside = mkdtempSync(join(tmpdir(), "outside-skills-"));
      const target =
        symlinkPath === ".agents" ? join(outside, "skills") : outside;
      const link = join(repo, symlinkPath);
      mkdirSync(dirname(link), { recursive: true });
      mkdirSync(join(target, "demo"), { recursive: true });
      writeFileSync(join(target, "demo", "SKILL.md"), "outside skill");
      symlinkSync(outside, link, "junction");

      await expect(discoverProject(repo)).rejects.toThrow(/without symlinks/);
      const wt = await createAgentWorktree("symlinked-root", repo);

      expect(existsSync(join(wt.path, ".agents", "skills", "demo"))).toBe(
        false,
      );
    },
  );

  it("excludes runtime state and the nested worktrees directory", async () => {
    const repo = initRepo();
    mkdirSync(join(getSessionsDir(repo)), { recursive: true });
    mkdirSync(sessionPath("sess-1", "file-history"), {
      recursive: true,
    });
    writeFileSync(join(getSessionsDir(repo), "s.sqlite"), "{}\n");
    writeFileSync(sessionPath("sess-1", "file-history", "img.png"), "x");
    mkdirSync(projectPath(repo), { recursive: true });
    writeFileSync(projectPath(repo, "permissions.yaml"), "rules: []\n");

    const wt = await createAgentWorktree("exclude-test", repo);

    expect(existsSync(join(wt.path, ".yukino"))).toBe(false);
    expect(existsSync(join(getSessionsDir(wt.path)))).toBe(false);
    expect(existsSync(yukinoPath("file-history"))).toBe(false);
    expect(existsSync(yukinoPath("worktrees", projectKey(wt.path)))).toBe(
      false,
    );
  });
});
