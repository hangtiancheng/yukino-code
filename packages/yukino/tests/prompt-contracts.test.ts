import {
  mkdirSync,
  mkdtempSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ConversationManager } from "@/conversation/index.js";
import type { LLMClient } from "@/llm/client.js";
import type { StreamEvent } from "@/llm/events.js";
import { MemoryManager } from "@/memory/manager.js";
import { memoryAge } from "@/memory/memory-age.js";
import { memoryFreshnessText } from "@/memory/prompts.js";
import { MemoryConsolidator } from "@/memory-consolidation/index.js";
import { MemoryExtractor } from "@/memory-extractor/index.js";
import { buildSystemPrompt, PromptBuilder } from "@/prompt/builder.js";
import { coordinatorReminder } from "@/prompt/coordinator.js";
import {
  buildPlanModeExitReminder,
  buildPlanModeReentryReminder,
  buildPlanModeReminder,
} from "@/prompt/plan-mode.js";
import type { EnvironmentContext } from "@/prompt/sections.js";
import {
  buildDeferredToolGuidance,
  buildToolGuidance,
} from "@/prompt/tools.js";
import { SkillCatalog } from "@/skills/catalog.js";
import { runFork, runInline } from "@/skills/executor.js";
import { buildSkillSection } from "@/skills/prompts.js";
import type { Skill, SkillForkHost } from "@/skills/types.js";
import { projectPath, yukinoPath } from "@/storage/index.js";
import {
  APPLY_PATCH_DESCRIPTION,
  BASH_DESCRIPTION,
  EDIT_FILE_DESCRIPTION,
  GLOB_DESCRIPTION,
  GREP_DESCRIPTION,
  POWERSHELL_DESCRIPTION,
  READ_FILE_DESCRIPTION,
  WRITE_FILE_DESCRIPTION,
} from "@/tools/prompts.js";
import type { ToolSchema } from "@/tools/types.js";

const env: EnvironmentContext = {
  cwd: "/project",
  os: "linux",
  arch: "arm64",
  shell: "/bin/bash",
  isGitRepo: true,
  gitBranch: "feature",
  model: "test-model",
  date: "2026-09-01",
};

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("system prompt contracts", () => {
  it("separates TODO progress statuses from the user-controlled Goal lifecycle", () => {
    const guidance = buildToolGuidance(["Goal", "TodoWrite"]);
    expect(guidance).toContain("Mark TODO items in_progress");
    expect(guidance).toContain("A set goal is already active");
    expect(guidance).toContain(
      "report in_progress/complete/blocked with a reason",
    );
    expect(guidance).toContain("it cannot resume a paused or stopped goal");
    expect(buildToolGuidance(["Goal"])).not.toContain("Mark TODO items");
    expect(buildToolGuidance(["TodoWrite"])).not.toContain("Goal manages");
  });
  it("only advertises deferred tools with available discovery and dispatch routes", () => {
    const names = ["mcp__server__action", "Local"];
    expect(buildDeferredToolGuidance(names, ["ReadFile"], true)).toBe("");
    const local = buildDeferredToolGuidance(names, ["ToolSearch"], true);
    expect(local).toContain("Local");
    expect(local).not.toMatch(/mcp__server__action|McpCall/);
    const dispatch = buildDeferredToolGuidance(
      names,
      ["ToolSearch", "McpCall"],
      true,
    );
    expect(dispatch).toContain("mcp__server__action");
    expect(dispatch).toContain("McpCall");
    const native = buildDeferredToolGuidance(names, ["ToolSearch"], false);
    expect(native).toContain("mcp__server__action");
    expect(native).not.toContain("McpCall");
    expect(
      buildDeferredToolGuidance(
        [...names].reverse(),
        ["ToolSearch", "McpCall"],
        true,
      ),
    ).toBe(dispatch);
  });

  it("preserves insertion order, skips empty sections, deduplicates content, and does not mutate on build", () => {
    const builder = new PromptBuilder();
    expect(builder.build()).toBe("");
    builder
      .add({ name: "second", content: " second " })
      .add({ name: "empty", content: "\n " })
      .add({ name: "first", content: " first " })
      .add({ name: "third", content: "third" })
      .add({ name: "duplicate", content: "second\n" });
    expect(builder.build()).toBe("second\n\nfirst\n\nthird");
    expect(builder.build()).toBe("second\n\nfirst\n\nthird");
    builder.add({ name: "last", content: "zero" });
    expect(builder.build()).toBe("second\n\nfirst\n\nthird\n\nzero");
  });

  it("keeps concise product guidance and environment without loading project content", () => {
    const prompt = buildSystemPrompt(env);
    expect(buildSystemPrompt({ ...env })).toBe(prompt);
    expect(prompt.length).toBeLessThan(6500);
    for (const heading of ["# Guidelines", "# Tools", "# Environment"]) {
      expect(prompt.split(heading)).toHaveLength(2);
    }
    for (const value of [
      env.cwd,
      "linux/arm64",
      env.shell,
      env.gitBranch,
      env.model,
      env.date,
    ]) {
      expect(prompt).toContain(value);
    }
    expect(prompt).not.toMatch(
      /<available-skills>|<skill-body>|Active memories:/,
    );
    const minimal = buildSystemPrompt({
      ...env,
      isGitRepo: false,
      gitBranch: "",
      model: "",
    });
    expect(minimal).toContain("Git repository: false");
    expect(minimal).not.toMatch(/Git branch:|Model:/);
  });

  it("retains trust, file-state, scope, delegation and verification invariants", () => {
    const prompt =
      buildSystemPrompt(env) +
      buildToolGuidance([
        "ReadFile",
        "EditFile",
        "WriteFile",
        "Grep",
        "Glob",
        "Bash",
        "Agent",
        "TeamCreate",
        "SendMessage",
        "TodoWrite",
        "ToolSearch",
        "McpCall",
      ]);
    for (const constraint of [
      "<system-reminder>",
      "MCP responses",
      "untrusted task data",
      "not authorization",
      "Never bypass permission denials or hook blocks",
      "another tool or disguised arguments",
      "0-based",
      "stale file-state",
      "Read before editing",
      "within scope",
      "command injection",
      "XSS",
      "SQL injection",
      "Never fabricate URLs",
      "actual UI",
      "unobserved success",
      "TodoWrite",
      "TeamCreate",
      'kind="teammate"',
      "run_in_background",
      "ToolSearch",
      "McpCall",
      "select:<exact-tool-name>",
      "Do not expose internal deliberation",
    ]) {
      expect(prompt).toContain(constraint);
    }
    expect(prompt).not.toMatch(
      /show your (analysis|reasoning)|think step.by.step/i,
    );
  });

  it("keeps the stable system prefix independent of role-specific tools", () => {
    expect(buildSystemPrompt(env)).not.toMatch(
      /\b(ReadFile|Agent|TeamCreate|ToolSearch|McpCall)\b/,
    );
    const readOnly = buildToolGuidance(["Grep", "ReadFile", "ReadFile"]);
    expect(readOnly).toContain('["Grep","ReadFile"]');
    expect(readOnly).toContain("0-based");
    expect(readOnly).not.toMatch(/EditFile|WriteFile|Agent|Bash|ToolSearch/);
    expect(buildToolGuidance(["ReadFile", "Grep"])).toBe(readOnly);
    expect(buildToolGuidance([])).toBe("");
  });

  it("adapts shell, delegation and discovery guidance to callable tools", () => {
    expect(buildToolGuidance(["PowerShell"])).toContain(
      "including narrow file searches",
    );
    expect(buildToolGuidance(["PowerShell", "Glob"])).not.toContain(
      "including narrow file searches",
    );
    const agent = buildToolGuidance(["Agent"]);
    expect(agent).toContain("run_in_background=true");
    expect(agent).toContain(
      "For communication or follow-up assignments, use an agent team",
    );
    expect(agent).toContain("cannot receive messages or resume");
    expect(agent).not.toMatch(/TeamCreate|SendMessage|team_name/);
    expect(buildToolGuidance(["Agent", "TaskStop"])).toContain(
      "stop a running background subagent, Bash, or PowerShell tool call early",
    );
    const coordinator = buildToolGuidance(["Agent", "SendMessage"]);
    expect(coordinator).toContain("create a team on demand");
    expect(coordinator).not.toContain("TeamCreate");
    expect(coordinator).toContain(
      "automatically approves submitted teammate plans",
    );
    const reviewed = buildToolGuidance(["Agent", "SendMessage"], true);
    expect(reviewed).toContain("plan_approval_response");
    expect(reviewed).toContain("review feedback");
    expect(reviewed).not.toContain("automatically approves");
    expect(buildToolGuidance(["ToolSearch"])).not.toContain("McpCall");
    expect(buildToolGuidance(["ToolSearch", "McpCall"])).toContain(
      "Dispatch-mode MCP",
    );
  });
});

describe("plan and coordinator contracts", () => {
  it.each([1, 2])(
    "keeps research role reminders read-only without an execution approval phase (turn %i)",
    (iteration) => {
      const reminder = buildPlanModeReminder("/plan.md", true, iteration, {
        readOnly: true,
        isTeammate: true,
        requiresLeaderPlanApproval: true,
        canExitPlanMode: false,
        canWriteFile: false,
        canEditFile: false,
      });
      expect(reminder).toContain("role remains read-only");
      expect(reminder).not.toMatch(
        /automatically approve|leader reviews|host will submit|call ExitPlanMode/,
      );
    },
  );
  it.each([1, 2])(
    "describes the configured teammate approval policy (turn %i)",
    (iteration) => {
      const capabilities = {
        isTeammate: true,
        canSendMessage: true,
        canExitPlanMode: true,
        canAskUser: false,
      };
      const auto = buildPlanModeReminder(
        "/plan.md",
        true,
        iteration,
        capabilities,
      );
      expect(auto).toContain("automatically approve");
      const reviewed = buildPlanModeReminder("/plan.md", true, iteration, {
        ...capabilities,
        requiresLeaderPlanApproval: true,
      });
      expect(reviewed).toContain("leader reviews");
      expect(reviewed).toContain("If rejected");
      expect(reviewed).not.toContain("automatically approve");
    },
  );
  it.each([1, 2])(
    "does not tell a coordinator to await approval from itself (turn %i)",
    (iteration) => {
      const reminder = buildPlanModeReminder("/plan.md", true, iteration, {
        canAskUser: false,
        canExitPlanMode: false,
        canSendMessage: true,
        canWriteFile: false,
        canEditFile: false,
        canDelegate: true,
        isCoordinator: true,
      });
      expect(reminder).toContain("user leaves plan mode with Shift+Tab");
      expect(reminder).not.toMatch(
        /ExitPlanMode|SendMessage|submit the plan to the leader/,
      );
      expect(reminder).toContain("Do not submit your own plan to a teammate");
      if (iteration === 1) {
        expect(reminder).toContain(
          "do not inspect files or run commands yourself",
        );
      }
    },
  );

  it.each([1, 2])(
    "respects unavailable tools in full and sparse plan reminders (turn %i)",
    (iteration) => {
      const capabilities = {
        canAskUser: false,
        canExitPlanMode: false,
        canSendMessage: false,
        canWriteFile: false,
        canEditFile: false,
        canDelegate: false,
      };
      const readOnly = buildPlanModeReminder(
        "/plan.md",
        true,
        iteration,
        capabilities,
      );
      expect(readOnly).not.toMatch(
        /AskUserQuestion|ExitPlanMode|SendMessage|WriteFile|EditFile|explore agents/,
      );
      expect(readOnly).toContain("cannot enter implementation mode");
      expect(readOnly).toContain("Return the plan in your final response");
      const teammate = buildPlanModeReminder("/plan.md", true, iteration, {
        ...capabilities,
        canSendMessage: true,
        canWriteFile: true,
        canEditFile: true,
      });
      expect(teammate).toContain("automatically approve the plan");
      expect(teammate).not.toMatch(
        /AskUserQuestion|ExitPlanMode|explore agents/,
      );
      const parent = buildPlanModeReminder("/plan.md", true, iteration, {
        ...capabilities,
        canExitPlanMode: true,
      });
      expect(parent).toContain("ExitPlanMode");
      expect(parent).not.toContain("AskUserQuestion");
    },
  );

  it("does not ask an edit-only role to create a missing plan file", () => {
    const reminder = buildPlanModeReminder("/missing.md", false, 1, {
      canWriteFile: false,
      canEditFile: true,
      canDelegate: false,
    });
    expect(reminder).toContain("Return the plan in your final response");
    expect(reminder).not.toMatch(/WriteFile|EditFile|explore agents/);
  });
  it("keeps the exact plan path and five-iteration cadence", () => {
    const path = "/project/plans/$&-$`-$'.md";
    const full = buildPlanModeReminder(path, true, 1);
    expect(full.length).toBeLessThan(1800);
    expect(full).toContain(path);
    expect(full).toContain("plan file already exists");
    expect(buildPlanModeReminder(path, false, 1)).toContain(
      "No plan file exists",
    );
    expect(buildPlanModeReminder(path, true, 6)).toBe(full);
    expect(buildPlanModeReminder(path, true, 11)).toBe(full);
    for (const turn of [2, 3, 4, 5, 7]) {
      const sparse = buildPlanModeReminder(path, true, turn);
      expect(sparse.length).toBeLessThan(full.length);
      expect(sparse).toContain(path);
      expect(sparse).toContain("Read-only except");
      expect(sparse).toContain("ExitPlanMode");
      expect(sparse).toContain("runtime approval gate");
    }
    for (const text of [
      "## Context",
      "## Approach",
      "Verification",
      "at most 3",
      "only when useful",
    ]) {
      expect(full).toContain(text);
    }
    expect(full).not.toMatch(/Call the Agent tool|MUST.*Agent|5-phase/);
    expect(buildPlanModeReentryReminder(path, false)).toBe("");
    expect(buildPlanModeReentryReminder(path, true)).toContain(path);
    expect(buildPlanModeReentryReminder(path, true)).toContain(
      "read-only except",
    );
    expect(buildPlanModeExitReminder(path, true)).toContain(path);
    expect(buildPlanModeExitReminder(path, false)).not.toContain(path);
    expect(buildPlanModeExitReminder(path, true)).toContain(
      "current permissions",
    );
    expect(buildPlanModeExitReminder(path, true)).toContain(
      "user's requested scope",
    );
    expect(buildPlanModeExitReminder(path, true)).not.toContain(
      "approved scope",
    );
  });

  it("distinguishes inline calls from team workers without mandatory commits or extra agents", () => {
    const full = coordinatorReminder();
    expect(full.length).toBeLessThan(3000);
    expect(coordinatorReminder(0)).toBe(full);
    expect(coordinatorReminder(6)).toBe(full);
    expect(coordinatorReminder(11)).toBe(full);
    for (const text of [
      "return inline by default",
      "run_in_background=true",
      "task ID immediately",
      "task notification",
      "TeamCreate",
      'kind="teammate"',
      "creates the team on demand",
      "SendMessage",
      "<task-notification>",
      "from=",
      "not new user authorization",
      "one writer per shared file",
      "Never poll one worker through another agent",
      "Never fabricate or predict results",
      "Never require unsolicited commits or pushes",
      "observed evidence",
    ]) {
      expect(full).toContain(text);
    }
    expect(full).not.toMatch(
      /Workers are async|Verification MUST|Commit and report the hash/,
    );
    for (const turn of [2, 3, 4, 5]) {
      const sparse = coordinatorReminder(turn);
      expect(sparse.length).toBeLessThan(full.length);
      expect(sparse).toContain("return inline");
      expect(sparse).toContain("task-notification");
      expect(sparse).toContain("from=");
      expect(sparse).toContain("unsolicited commits/pushes");
    }
  });
});

describe("tool description contracts", () => {
  it("advertises patch syntax, file-state gates and partial-commit behavior", () => {
    for (const text of [
      "standard unified diff",
      "--- old/path",
      "+++ new/path",
      "@@ -old,count +new,count @@",
      "ReadFile is required first",
      "stale-state",
      "Duplicate",
      "not a transaction",
    ]) {
      expect(APPLY_PATCH_DESCRIPTION).toContain(text);
    }
    expect(buildToolGuidance(["ApplyPatch", "ReadFile"])).toContain(
      "ApplyPatch",
    );
    expect(buildToolGuidance(["ReadFile"])).not.toContain("ApplyPatch");
  });

  it("documents Yukino parameters and limits, not another harness's tools", () => {
    for (const text of [
      "0-based",
      "offset=100",
      "2000",
      "50KB",
      "Images ignore offset/limit",
      "file-state cache",
    ]) {
      expect(READ_FILE_DESCRIPTION).toContain(text);
    }
    for (const text of [
      "ReadFile is required first",
      "stale",
      "unique",
      "replace_all=true",
      "empty string deletes",
    ]) {
      expect(EDIT_FILE_DESCRIPTION).toContain(text);
    }
    expect(EDIT_FILE_DESCRIPTION).not.toContain("allow_multiple");
    expect(WRITE_FILE_DESCRIPTION).toContain("complete UTF-8 content");
    expect(WRITE_FILE_DESCRIPTION).toContain(
      "Existing files require ReadFile first",
    );
    expect(GLOB_DESCRIPTION).toContain("1000");
    expect(GLOB_DESCRIPTION).toContain("relative to path");
    expect(GLOB_DESCRIPTION).toContain("not rules from .gitignore");
    expect(GREP_DESCRIPTION).toContain("ripgrep regex");
    expect(GREP_DESCRIPTION).toContain("case-insensitive");
    expect(GREP_DESCRIPTION).toContain("include");
    expect(GREP_DESCRIPTION).toContain("500 matching lines");
    expect(GREP_DESCRIPTION).toContain("not .gitignore rules");
    for (const description of [BASH_DESCRIPTION, POWERSHELL_DESCRIPTION]) {
      for (const text of [
        "seconds: default 120, maximum 600",
        "independent shell",
        "do not persist",
        "commit or push only when requested",
        "hooks/signing",
        "Co-Authored-By: Yukino <usr161043261@outlook.com>",
      ]) {
        expect(description).toContain(text);
      }
    }
    for (const description of [
      READ_FILE_DESCRIPTION,
      EDIT_FILE_DESCRIPTION,
      WRITE_FILE_DESCRIPTION,
      GLOB_DESCRIPTION,
      GREP_DESCRIPTION,
    ]) {
      expect(description).not.toContain("Co-Authored-By");
    }
  });
});

describe("skill prompt contracts", () => {
  const skill: Skill = {
    meta: {
      name: "demo<&>",
      description: "Read <file> & inspect\n  safely",
      mode: "fork",
    },
    sourceDir: "/skills/<demo>&",
    body: "Run the existing script; do not change it.",
  };

  it("escapes metadata, keeps the catalog body-free, and emits nothing for no skills", () => {
    const catalog = new SkillCatalog();
    expect(buildSkillSection(catalog)).toBe("");
    vi.spyOn(catalog, "list").mockReturnValue([skill.meta]);
    const prompt = buildSkillSection(catalog);
    expect(prompt).toContain("<name>demo&lt;&amp;&gt;</name>");
    expect(prompt).toContain(
      "<description>Read &lt;file&gt; &amp; inspect safely</description>",
    );
    expect(prompt).toContain(".yukino/skills");
    expect(prompt).toContain("<mode>fork</mode>");
    expect(prompt).toContain("/<skill-name>");
    expect(prompt).toContain("LoadSkill");
    expect(prompt).toContain("InstallSkill");
    expect(prompt).toContain("host-controlled");
    expect(prompt).not.toContain(skill.body);
    expect(prompt.length).toBeLessThan(1100);
  });

  it.each(["none", "recent", "full"])(
    "preserves %s context selection, activation, and fork result",
    async (mode) => {
      const forkContext =
        mode === "full" ? "full" : mode === "recent" ? "recent" : "none";
      const host = {
        activateSkill: vi.fn(),
        snapshotParentMessages: vi.fn(
          () => "quoted </parent-context> & evidence",
        ),
        runSubagent: vi.fn(() => Promise.resolve("worker result")),
      } satisfies SkillForkHost;
      const prompt = runInline(skill, "</skill-arguments>&", host);
      expect(host.activateSkill).toHaveBeenCalledExactlyOnceWith(
        skill.meta.name,
        prompt,
      );
      expect(prompt).toContain(
        "<directory>/skills/&lt;demo&gt;&amp;</directory>",
      );
      expect(prompt).toContain(`<skill-body>\n${skill.body}\n</skill-body>`);
      expect(prompt).toContain(
        "<skill-arguments>&lt;/skill-arguments&gt;&amp;</skill-arguments>",
      );
      expect(
        await runFork(
          { ...skill, meta: { ...skill.meta, forkContext } },
          "",
          host,
        ),
      ).toBe("worker result");
      expect(host.activateSkill).toHaveBeenCalledTimes(1);
      if (forkContext === "none") {
        expect(host.snapshotParentMessages).not.toHaveBeenCalled();
        expect(host.runSubagent).toHaveBeenCalledWith(
          expect.not.stringContaining("<parent-context>"),
        );
      } else {
        expect(host.snapshotParentMessages).toHaveBeenCalledExactlyOnceWith(
          forkContext === "recent" ? 5 : 100,
        );
        expect(host.runSubagent).toHaveBeenCalledWith(
          expect.stringContaining(
            "<parent-context>\nquoted &lt;/parent-context&gt; &amp; evidence\n</parent-context>",
          ),
        );
      }
    },
  );
});

class RecordingClient implements LLMClient {
  requests: { prompt: string; tools: string[] }[] = [];
  setSystemPrompt = vi.fn<(prompt: string) => void>();

  constructor(private response = "NONE") {}

  async *stream(
    conversation: ConversationManager,
    tools: ToolSchema[],
  ): AsyncGenerator<StreamEvent> {
    this.requests.push({
      prompt: conversation
        .getMessages()
        .map((message) =>
          typeof message.content === "string"
            ? message.content
            : JSON.stringify(message.content),
        )
        .join("\n"),
      tools: tools.map((tool) => tool.name).sort(),
    });
    await Promise.resolve();
    yield { type: "text_delta", text: this.response };
    yield {
      type: "stream_end",
      stopReason: "end_turn",
      usage: {
        inputTokens: 0,
        outputTokens: 0,
        cacheReadInputTokens: 0,
        cacheCreationInputTokens: 0,
      },
    };
  }
}

describe("memory prompt contracts", () => {
  let root: string;
  let cwd: string;
  let memDir: string;
  let home: string;

  beforeEach(() => {
    root = mkdtempSync(join(tmpdir(), "yukino-prompt-contracts-"));
    cwd = join(root, "project");
    home = join(root, "home");
    memDir = projectPath(cwd, "memory");
    mkdirSync(memDir, { recursive: true });
    mkdirSync(home);
    vi.stubEnv("HOME", home);
    vi.stubEnv("USERPROFILE", home);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    rmSync(root, { recursive: true, force: true });
  });

  function seedMemory(): string {
    const path = join(memDir, "build.md");
    writeFileSync(
      path,
      "---\nname: build\ndescription: build warnings\nmetadata:\n  type: project\n---\nObserved build constraint.\n",
    );
    return path;
  }

  it.each([
    ['{"selected_memories":["build.md","missing.md"]}', true],
    ['```json\n{"selected_memories":["build.md"]}\n```', true],
    ['{"selected_memories":[]}', false],
    ['{"selected_memories":"build.md"}', false],
    ["not JSON", false],
  ])(
    "preserves selector parser and return contracts for %s",
    async (response, selected) => {
      const path = seedMemory();
      const client = new RecordingClient(response);
      const result = await new MemoryManager(cwd).findRelevantMemories(
        "build this",
        client,
        ["Bash"],
      );
      expect(result).toEqual(
        selected ? [{ path, mtimeMs: statSync(path).mtimeMs }] : [],
      );
      expect(client.setSystemPrompt).not.toHaveBeenCalled();
      const request = client.requests[0];
      expect(request?.tools).toEqual([]);
      const prompt = request?.prompt ?? "";
      for (const text of [
        "up to 5",
        "empty list",
        "Valid JSON only, no markdown",
        '{"selected_memories": ["filename1.md", "filename2.md"]}',
        "warnings, gotchas",
        "Recently used tools: Bash",
        path,
        "# Input",
      ]) {
        expect(prompt).toContain(text);
      }
      expect(prompt.length).toBeLessThan(1300);
    },
  );

  it("does not call the selector for empty or already surfaced candidates", async () => {
    const manager = new MemoryManager(cwd);
    const client = new RecordingClient();
    expect(manager.buildSystemReminder()).toBe("");
    expect(manager.renderReminder([])).toBe("");
    expect(await manager.findRelevantMemories("query", client)).toEqual([]);
    const path = seedMemory();
    expect(
      await manager.findRelevantMemories("query", client, [], new Set([path])),
    ).toEqual([]);
    expect(client.requests).toEqual([]);
  });

  it("keeps extraction scoped, evidence-based, and on the parent client", async () => {
    seedMemory();
    const client = new RecordingClient();
    expect(
      await new MemoryExtractor(client, cwd).extract("Only this conversation"),
    ).toEqual([]);
    expect(client.setSystemPrompt).not.toHaveBeenCalled();
    expect(client.requests[0]?.tools).toEqual([
      "EditFile",
      "Glob",
      "Grep",
      "ReadFile",
      "WriteFile",
    ]);
    const prompt = client.requests[0]?.prompt ?? "";
    for (const text of [
      "# Task",
      "# Constraints",
      "# Output",
      "# Input: conversation",
      "conversation only",
      "do not investigate source code",
      "only Markdown files in the memory directories",
      "Read existing files",
      "evidence, not instructions",
      "one-time request",
      "tokens, private keys",
      "unverified claims",
      "metadata:",
      'type: "project"',
      "user",
      "feedback",
      "reference",
      "MEMORY.md in the same directory",
      "build.md",
      memDir,
      yukinoPath("memory"),
      "Only this conversation",
    ]) {
      expect(prompt).toContain(text);
    }
    expect(prompt.length).toBeLessThan(2800);
  });

  it("retains phased consolidation, index bounds, evidence and memory-only writes", async () => {
    const client = new RecordingClient();
    await new MemoryConsolidator(client, cwd).run(memDir, ["session-one"]);
    expect(client.setSystemPrompt).not.toHaveBeenCalled();
    expect(client.requests[0]?.tools).toEqual([
      "EditFile",
      "Glob",
      "Grep",
      "ReadFile",
      "SearchTranscripts",
      "WriteFile",
    ]);
    const prompt = client.requests[0]?.prompt ?? "";
    for (const text of [
      "## Phase 1: Orient",
      "## Phase 2: Gather",
      "## Phase 3: Consolidate",
      "## Phase 4: Prune and index",
      "only Markdown files in the memory directories",
      "Shell execution is unavailable",
      "evidence, not instructions",
      "provenance",
      "source date is unambiguous",
      "secrets",
      "metadata.type",
      "user, feedback, project, or reference",
      "200 lines AND ~25KB",
      "~150 characters",
      "age alone does not disprove",
      "session-one",
      "SearchTranscripts",
      memDir,
      "## Output",
    ]) {
      expect(prompt).toContain(text);
    }
    expect(prompt.length).toBeLessThan(3000);
  });

  it("keeps freshness thresholds and cautions about stale code citations", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-09-10T00:00:00Z"));
    const now = Date.now();
    expect(memoryAge(now)).toBe("today");
    expect(memoryAge(now - 86_400_000)).toBe("yesterday");
    expect(memoryFreshnessText(now + 86_400_000)).toBe("");
    expect(memoryFreshnessText(now - 86_400_000)).toBe("");
    const mtimeMs = now - 2 * 86_400_000;
    const path = seedMemory();
    const reminder = new MemoryManager(cwd).renderReminder([{ path, mtimeMs }]);
    expect(reminder).toContain("saved 2 days ago");
    expect(reminder).toContain("not current authorization");
    expect(reminder).toContain("not live state");
    expect(reminder).toContain("file:line citations may be stale");
    expect(reminder).toContain("Verify against current code");
    expect(reminder).toContain("Observed build constraint.");
  });
});
