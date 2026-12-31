import { existsSync, lstatSync } from "node:fs";
import { realpath } from "node:fs/promises";
import { dirname, join, resolve, sep } from "node:path";

import { execa } from "execa";

import {
  MAX_UNTRACKED_SKILL_DEPTH,
  SKILL_GIT_QUERY_TIMEOUT_MS,
} from "@/project/constants.js";
import { SKILLS_AGENTS_DIR_NAME, SKILL_FILE_NAME } from "@/skills/constants.js";
import { isPathWithin, relativePathWithin } from "@/utils/paths.js";

export function hasSkillFile(dir: string): boolean {
  try {
    return (
      lstatSync(join(dir, SKILL_FILE_NAME), {
        throwIfNoEntry: false,
      })?.isFile() === true
    );
  } catch {
    return false;
  }
}

export async function resolveSkillLink(
  cwd: string,
  path: string,
): Promise<string | undefined> {
  const target = await realpath(path).catch(() => undefined);
  if (
    !target ||
    !isPathWithin(cwd, target) ||
    !lstatSync(target, { throwIfNoEntry: false })?.isDirectory() ||
    !hasSkillFile(target)
  ) {
    return undefined;
  }
  return target;
}

async function trackedSkillDirs(
  cwd: string,
  target: string,
): Promise<Set<string>> {
  const dirs = new Set<string>();
  const rel = relativePathWithin(cwd, target);
  if (!rel || !existsSync(join(cwd, ".git"))) {
    return dirs;
  }
  try {
    const { stdout } = await execa(
      "git",
      ["-C", cwd, "ls-files", "-z", "--cached", "--", rel],
      { timeout: SKILL_GIT_QUERY_TIMEOUT_MS },
    );
    for (const file of stdout.split("\0")) {
      if (!file) {
        continue;
      }
      let dir = dirname(resolve(cwd, ...file.split("/")));
      while (isPathWithin(target, dir)) {
        dirs.add(dir);
        if (dir === target) {
          break;
        }
        dir = dirname(dir);
      }
    }
  } catch {
    return dirs;
  }
  return dirs;
}

export type LinkedSkillScan = (
  parent: string,
  child: string,
  untrackedDepth: number,
) => number | undefined;

export async function createLinkedSkillScan(
  cwd: string,
  target: string,
): Promise<LinkedSkillScan> {
  const trackedDirs = await trackedSkillDirs(cwd, target);
  return (parent, child, untrackedDepth) => {
    if (
      relativePathWithin(cwd, parent)
        ?.split(sep)
        .includes(SKILLS_AGENTS_DIR_NAME)
    ) {
      return 0;
    }
    const depth = trackedDirs.has(parent) ? 0 : untrackedDepth;
    if (depth >= MAX_UNTRACKED_SKILL_DEPTH && !trackedDirs.has(child)) {
      return undefined;
    }
    return depth + 1;
  };
}
