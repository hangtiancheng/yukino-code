import type { MCPExposure, MCPServerConfig } from "@/mcp/config.js";

export type ToolInvocationEntry =
  "direct" | "host" | "dispatch" | "code-mode" | "app" | "resource";
export interface RegistryPolicy {
  role?: string;
  allowlist?: readonly string[];
  denylist?: readonly string[];
  codeModeEnabled?: boolean;
  codeModeMode?: "off" | "on" | "only";
  codeModeInlineBudget?: number;
}
export interface ToolAuthorization {
  name: string;
  entry: ToolInvocationEntry;
  generation: number;
  role?: string;
}

function toolPattern(pattern: string): RegExp {
  return new RegExp(
    `^${pattern
      .split("*")
      .map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"))
      .join(".*")}$`,
    "u",
  );
}

/** Exact names win; otherwise the first matching wildcard wins, then the server default. */
export function resolveMCPExposure(
  config: MCPServerConfig,
  name: string,
): MCPExposure {
  const rules = config.tool_exposure ?? [];
  return (
    rules.find((rule) => rule.tool === name)?.exposure ??
    rules.find(
      (rule) => rule.tool.includes("*") && toolPattern(rule.tool).test(name),
    )?.exposure ??
    config.exposure ??
    "deferred"
  );
}

function compileToolPatterns(
  patterns: readonly string[],
): (name: string) => boolean {
  const names = new Set<string>();
  const wildcards: RegExp[] = [];
  for (const pattern of patterns) {
    if (pattern.includes("*")) {
      wildcards.push(toolPattern(pattern));
    } else {
      names.add(pattern);
    }
  }
  return (name) =>
    names.has(name) || wildcards.some((pattern) => pattern.test(name));
}

export function compileToolPolicy(
  policy: RegistryPolicy,
): (name: string) => boolean {
  const denies = policy.denylist && compileToolPatterns(policy.denylist);
  const allows = policy.allowlist && compileToolPatterns(policy.allowlist);
  return (name) => !denies?.(name) && (!allows || allows(name));
}
