import { stat } from "node:fs/promises";
import { relative, sep } from "node:path";

import type { Path as GlobPath } from "glob";
import { globIterate } from "glob";

import { SKIP_DIRS } from "@/tools/constants.js";
import {
  DEFAULT_FILE_MATCH_LIMIT,
  DEFAULT_SCAN_MAX_FILES,
  MIN_SCAN_VISITED_BUDGET,
  SCAN_VISITED_BUDGET_MULTIPLIER,
} from "@/utils/constants.js";

export async function scanCwdFiles(
  root: string,
  max = DEFAULT_SCAN_MAX_FILES,
  signal?: AbortSignal,
): Promise<string[]> {
  if (max <= 0) {
    return [];
  }
  const budget = Math.max(
    MIN_SCAN_VISITED_BUDGET,
    max * SCAN_VISITED_BUDGET_MULTIPLIER,
  );
  const visited = new Set<string>();
  const ignored = (entry: GlobPath) => {
    const path = entry.fullpath();
    if (path === root) {
      return false;
    }
    if (!visited.has(path)) {
      if (visited.size >= budget) {
        return true;
      }
      visited.add(path);
    }
    return entry.name.startsWith(".") || SKIP_DIRS.has(entry.name);
  };
  const files: string[] = [];
  for await (const entry of globIterate("**/*", {
    cwd: root,
    nodir: true,
    withFileTypes: true,
    signal,
    ignore: {
      ignored,
      childrenIgnored: (entry) => entry.isSymbolicLink() || ignored(entry),
    },
  })) {
    signal?.throwIfAborted();
    if (entry.isSymbolicLink()) {
      try {
        if (!(await stat(entry.fullpath())).isFile()) {
          continue;
        }
      } catch {
        continue;
      }
    }
    files.push(relative(root, entry.fullpath()).split(sep).join("/"));
    if (files.length >= max) {
      break;
    }
  }
  signal?.throwIfAborted();
  return files.sort();
}

/**
 * Filters scanned files the way the terminal @-mention dropdown does:
 * prefix matches first, then substring matches, capped.
 */
export function filterFileMatches(
  files: readonly string[],
  query: string,
  limit = DEFAULT_FILE_MATCH_LIMIT,
): string[] {
  if (limit <= 0) {
    return [];
  }
  const q = query.toLowerCase();
  if (!q) {
    return files.slice(0, limit);
  }
  const prefixMatches: string[] = [];
  const otherMatches: string[] = [];
  for (const file of files) {
    const name = file.toLowerCase();
    if (name.startsWith(q)) {
      prefixMatches.push(file);
      if (prefixMatches.length >= limit) {
        return prefixMatches;
      }
    } else if (otherMatches.length < limit && name.includes(q)) {
      otherMatches.push(file);
    }
  }
  return prefixMatches.concat(
    otherMatches.slice(0, limit - prefixMatches.length),
  );
}
