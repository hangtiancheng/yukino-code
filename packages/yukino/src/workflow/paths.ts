import { resolve } from "node:path";

import { isPathWithin } from "@/utils/paths.js";

export function containsPath(base: string, target: string): boolean {
  return isPathWithin(base, resolve(base, target));
}

export function sanitizeWorkflowName(name: string): string | null {
  if (typeof name !== "string" || name.length === 0) {
    return null;
  }
  if (name.includes("/") || name.includes("\\")) {
    return null;
  }
  if (name.includes("\0")) {
    return null;
  }
  if (name === "." || name === "..") {
    return null;
  }
  return name;
}
