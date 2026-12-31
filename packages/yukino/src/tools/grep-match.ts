import { relative } from "node:path";

import { takeUtf8Prefix, utf8ByteLength } from "./shell-output.ts";

export interface GrepBudget {
  maxMatches: number;
  maxBytes: number;
}

export interface GrepWorkerData {
  cwd: string;
  files: string[];
  pattern: string;
  maxFileBytes: number;
  maxLineBytes: number;
  budget: GrepBudget;
}

export interface GrepMatch {
  text: string;
  shortened: boolean;
}

// Retain the first overflowing match so SearchOutput can report the correct limit.
export class GrepBatch {
  readonly matches: GrepMatch[] = [];
  private bytes = 0;

  private readonly budget: GrepBudget;

  constructor(budget: GrepBudget) {
    this.budget = budget;
  }

  get probeCount(): number {
    return this.budget.maxMatches - this.matches.length + 1;
  }

  append(match: GrepMatch): boolean {
    this.bytes += utf8ByteLength(match.text) + Number(this.matches.length > 0);
    this.matches.push(match);
    return this.probeCount > 0 && this.bytes <= this.budget.maxBytes;
  }
}

export function grepMatch(
  cwd: string,
  path: string,
  line: number,
  raw: string,
  maxBytes: number,
): GrepMatch {
  const content = raw.replace(/\r?\n?$/u, "");
  const preview = takeUtf8Prefix(content, maxBytes);
  const shortened = preview.length < content.length;
  return {
    text: `${relative(cwd, path)}:${String(line)}:${preview}${shortened ? "…" : ""}`,
    shortened,
  };
}
