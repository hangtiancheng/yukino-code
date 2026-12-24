import { stripVTControlCharacters } from "node:util";

import { renderToString, render as mount } from "ink";
import { createElement, type ReactNode } from "react";

import { RuntimePreferencesSchema } from "../../../packages/yukino/src/config/preferences.ts";
import { parseSessionResumeCommand } from "../../../packages/yukino/src/session/resume.ts";
import { AskUserDialog } from "../../../packages/yukino/src/ui/ask-user-dialog.tsx";
import { Footer } from "../../../packages/yukino/src/ui/footer.tsx";
import { ModelSelect } from "../../../packages/yukino/src/ui/model-select.tsx";
import { PlanApprovalDialog } from "../../../packages/yukino/src/ui/plan-approval.tsx";
import { ProviderSelect } from "../../../packages/yukino/src/ui/provider-select.tsx";
import { SessionSelector } from "../../../packages/yukino/src/ui/session-selector.tsx";
import { SettingsDialog } from "../../../packages/yukino/src/ui/settings-dialog.tsx";
import { ThinkingSelect } from "../../../packages/yukino/src/ui/thinking-select.tsx";
import { AvailableRows } from "../../../packages/yukino/src/ui/use-terminal-layout.ts";
import { VirtualTerminal } from "../../../packages/yukino/tests/helpers/virtual-terminal.ts";

const cwd = process.cwd();
const sessions = ["Alpha", "雪之下的代码", "🧊 Example"].map((name, index) => ({
  cwd,
  projectKey: "project",
  id: "session-" + String(index),
  metadata: { name, tags: ["foo"] },
  firstMessage: "example",
  messageCount: 1,
  modTime: new Date(0),
  lastUserMessageTime: null,
  size: 100,
}));
const providers = sessions.map(({ metadata }, index) => ({
  name: metadata.name,
  protocol: "openai" as const,
  model: "model",
  base_url: "https://example.org/" + String(index),
  api_key: "local",
}));
const models = providers.map(({ name }, i) => ({
  id: i === 1 ? "model" : "model-" + String(i),
  display_name: name,
}));
const questions = [false, true].map((multiSelect) => ({
  question: "Choose a model",
  options: providers.map(({ name }) => ({
    label: name,
    description: "model description",
  })),
  multiSelect,
  allowCustomAnswer: true,
}));
const values = RuntimePreferencesSchema.parse({});
const dialogs = [];
const noop = () => undefined;
for (const columns of [12, 24, 32, 44, 48, 59, 60, 80, 96, 120]) {
  Object.defineProperty(process.stdout, "columns", {
    value: columns,
    configurable: true,
  });
  for (const rows of [5, 8, 12, 20]) {
    const render = (node: ReactNode) =>
      stripVTControlCharacters(
        renderToString(
          createElement(AvailableRows.Provider, { value: rows }, node),
          { columns },
        ),
      );
    const terminal = new VirtualTerminal(columns, rows + 3);
    const instance = mount(
      createElement(
        AvailableRows.Provider,
        { value: rows },
        createElement(AskUserDialog, { questions, onComplete: noop }),
      ),
      {
        stdout: terminal.stdout,
        stdin: terminal.stdin,
        interactive: true,
        patchConsole: false,
        exitOnCtrlC: false,
      },
    );
    await instance.waitUntilRenderFlush();
    await terminal.flush();
    const ask = terminal.bufferLines().join("\n").trimEnd();
    const exit = instance.waitUntilExit();
    instance.unmount();
    await exit;
    instance.cleanup();
    terminal.dispose();
    dialogs.push({
      columns,
      rows,
      footers: ["default", "plan", "acceptEdits", "bypassPermissions"].map(
        (permissionMode, index) => {
          const contextTokens = [0, 699, 700, 900][index] ?? 0;
          const contextWindow = index === 0 ? 0 : 1000;
          return {
            permissionMode,
            contextTokens,
            contextWindow,
            view: render(
              createElement(Footer, {
                contextTokens,
                contextWindow,
                permissionMode,
                inputTokens: 123456,
                outputTokens: 789,
                model: "模型",
                provider: "local",
                sessionId: "0123456789abcdef",
                thinkingLevel: "high",
                cwd,
              }),
            ),
          };
        },
      ),
      provider: render(
        createElement(ProviderSelect, {
          providers,
          currentProviderIndex: 1,
          onSelect: noop,
          onCancel: noop,
        }),
      ),
      models: (["loading", "ready", "empty", "error"] as const).map(
        (status) => ({
          status,
          view: render(
            createElement(ModelSelect, {
              currentModel: "model",
              state: { status, models: status === "ready" ? models : [] },
              onSelect: noop,
              onCancel: noop,
            }),
          ),
        }),
      ),
      settings: render(
        createElement(SettingsDialog, {
          values,
          sources: [],
          model: "model",
          thinking: "high",
          onChange: () => Promise.resolve(),
          onModel: () => Promise.resolve(),
          onThinking: noop,
          onClose: noop,
        }),
      ),
      thinking: render(
        createElement(ThinkingSelect, {
          currentLevel: "high",
          onSelect: noop,
          onCancel: noop,
        }),
      ),
      ask,
      plan: render(createElement(PlanApprovalDialog, { onSelect: noop })),
      sessions: ["", "雪", "name:alpha", "tag:", "unknown"].map((query) => ({
        query,
        view: render(
          createElement(SessionSelector, {
            sessions,
            currentSessionId: "session-1",
            initialQuery: query,
            cwd,
            onSelect: noop,
            onCancel: noop,
          }),
        ),
      })),
    });
  }
}
const args = [
  "",
  "--all --archived",
  "--all tag:",
  "--unknown",
  "a",
  "../invalid",
  "--all " + "x ".repeat(33),
  "--all " + "🧊".repeat(256),
  "--all " + "🧊".repeat(257),
];
for (const key of ["cwd", "destination", "copy", "id", "ID", "unknown"]) {
  for (const value of [true, false, 1, null, {}, "", "relative", cwd, "id"]) {
    args.push(JSON.stringify({ id: "a", [key]: value }));
  }
}
const commands = args.map((input) => {
  try {
    return { input, expected: parseSessionResumeCommand(input) };
  } catch {
    return { input, expected: null };
  }
});
process.stdout.write(
  JSON.stringify({
    dialogs,
    models,
    questions,
    commands,
    cwd,
    providers,
    sessions: sessions.map((s) => ({ ...s, ...s.metadata })),
  }),
);
