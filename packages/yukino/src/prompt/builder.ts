import { existsSync } from "node:fs";
import { platform, arch } from "node:os";
import { dirname, join } from "node:path";

import { execa } from "execa";

import { createChildLogger } from "@/logger/index.js";
import {
  GIT_BRANCH_MAX_LENGTH,
  GIT_PROBE_TIMEOUT_MS,
} from "@/prompt/constants.js";
import type { Section, EnvironmentContext } from "@/prompt/sections.js";
import {
  identitySection,
  systemSection,
  doingTasksSection,
  executingActionsSection,
  usingToolsSection,
  toneStyleSection,
  outputEfficiencySection,
  environmentSection,
} from "@/prompt/sections.js";
import { defaultShell } from "@/utils/shell.js";

const log = createChildLogger({ module: "prompt" });

export class PromptBuilder {
  private sections: Section[] = [];

  add(s: Section): this {
    this.sections.push(s);
    return this;
  }

  build(): string {
    const contents = this.sections.map((s) => s.content.trim()).filter(Boolean);
    return [...new Set(contents)].join("\n\n");
  }
}

export async function detectEnvironment(
  cwd: string,
  options: { skipGit?: boolean } = {},
): Promise<EnvironmentContext> {
  const env: EnvironmentContext = {
    cwd,
    os: platform(),
    arch: arch(),
    shell: process.env.SHELL ?? defaultShell(),
    isGitRepo: false,
    gitBranch: "",
    model: "",
    date: new Date().toISOString().split("T")[0],
  };

  if (options.skipGit) {
    let directory = cwd;
    while (true) {
      if (existsSync(join(directory, ".git"))) {
        env.isGitRepo = true;
        break;
      }
      const parent = dirname(directory);
      if (parent === directory) {
        break;
      }
      directory = parent;
    }
    return env;
  }
  if (
    (await gitProbe(["rev-parse", "--is-inside-work-tree"], cwd)) === "true"
  ) {
    env.isGitRepo = true;
    const branch = await gitProbe(["rev-parse", "--abbrev-ref", "HEAD"], cwd);
    if (branch) {
      env.gitBranch = branch.slice(0, GIT_BRANCH_MAX_LENGTH);
    }
  }

  return env;
}

async function gitProbe(
  args: string[],
  cwd: string,
): Promise<string | undefined> {
  try {
    const { stdout } = await execa("git", args, {
      cwd,
      stdio: ["ignore", "pipe", "ignore"],
      timeout: GIT_PROBE_TIMEOUT_MS,
    });
    return stdout.trim();
  } catch (err) {
    log.debug({ err }, "optional Git environment probe unavailable");
    return undefined;
  }
}

// The system prompt carries the product definitions plus a small environment
// section (work dir, platform, git state, date); within a session it is a single
// stable block that keeps the prompt-cache prefix intact. Project instructions,
// auto-memories, and the skill listing are all project-scoped and injected into
// the conversation via conversation.injectLongTermMemory as a system-reminder
// message.
export function buildSystemPrompt(env: EnvironmentContext): string {
  const b = new PromptBuilder();
  b.add(identitySection());
  b.add(systemSection());
  b.add(doingTasksSection());
  b.add(executingActionsSection());
  b.add(usingToolsSection());
  b.add(toneStyleSection());
  b.add(outputEfficiencySection());
  b.add(environmentSection(env));
  return b.build();
}
