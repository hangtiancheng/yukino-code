import {
  createDefaultRegistry,
  isSteerableCommand,
  resolve,
} from "../../../packages/yukino/src/commands/commands.ts";
import {
  parseCommandArgs,
  renderBody,
} from "../../../packages/yukino/src/commands/loader.ts";
import {
  RuntimePreferencesSchema,
  PreferencesPatchSchema,
  mergePreferences,
} from "../../../packages/yukino/src/config/preferences.ts";
import { requestProjectTrust } from "../../../packages/yukino/src/session/actions.ts";
import { sessionTreeLabel } from "../../../packages/yukino/src/session/tree-label.ts";
import {
  PALETTES,
  MODE_DISPLAY,
  PERMISSION_MODE_CYCLE,
} from "../../../packages/yukino/src/theme/constants.ts";
import { layoutInputRows } from "../../../packages/yukino/src/ui/input-navigation.ts";
import { renderInteractionSummary } from "../../../packages/yukino/src/ui/interaction-summary.ts";
import { getListWindowStart } from "../../../packages/yukino/src/ui/list-window.ts";
import { renderMarkdown } from "../../../packages/yukino/src/ui/markdown.ts";
import { selectorChrome } from "../../../packages/yukino/src/ui/selector-layout.ts";
import { updateSelectorQuery } from "../../../packages/yukino/src/ui/selector-search.ts";
import { formatToolOutputPreview } from "../../../packages/yukino/src/ui/tool-preview.ts";
import { plainTerminalText } from "../../../packages/yukino/src/utils/index.ts";

const registry = createDefaultRegistry();
const commands = registry.listCommands().map(({ name }) => name);
const cases = [];
for (const name of commands) {
  for (const input of [
    "/" + name,
    "/" + name.toUpperCase() + "\t参数 🧊",
    "/skill " + name + " first     second",
    "/" + name + "\ufefftest",
    "/" + name + "\u3000value",
  ]) {
    const cmd = resolve(input, registry);
    cases.push({ input, name: cmd?.name ?? "", args: cmd?.args ?? "" });
  }
}
const body = "$1, $2, $@, ${3:-missing}, ${@:2:2}, $ARGUMENTS";
const templates = [
  "",
  "test",
  'one "two words"',
  '"x y" 1 2 3',
  "'one two' foo\\ bar 中文",
  "$@ $1",
  "one\ttwo\nthree",
].map((args) => ({
  args,
  parsed: parseCommandArgs(args),
  body,
  rendered: renderBody(body, args),
}));
const preferences = [];
const defaults = RuntimePreferencesSchema.parse({});
for (const [group, defaultValue] of Object.entries(defaults)) {
  for (const field of typeof defaultValue === "object"
    ? Object.keys(defaultValue)
    : [null]) {
    for (const v of [
      true,
      false,
      null,
      {},
      [],
      -1,
      0,
      1,
      2,
      3,
      3.1,
      4,
      8,
      20,
      21,
      12000,
      48000,
      1e9,
      "",
      "on",
      "off",
      "only",
      "light",
      "dark",
      "auto",
      "one-at-a-time",
      "all",
      "other",
    ]) {
      const patch = { [group]: field ? { [field]: v } : v };
      const result = PreferencesPatchSchema.safeParse(patch);
      preferences.push({
        patch,
        expected: result.success
          ? mergePreferences(defaults, result.data)
          : null,
      });
    }
  }
}
const frames = [],
  windows = [];
for (let rows = 0; rows <= 40; rows++) {
  for (const subtitle of [false, true]) {
    for (const title of [false, true]) {
      frames.push({
        rows,
        subtitle,
        title,
        expected: selectorChrome(rows, subtitle, title),
      });
    }
  }
  for (let count = 0; count <= 12; count++) {
    for (const cursor of [-1, 0, 1, rows - 1, rows, rows + 1]) {
      windows.push({
        items: rows,
        cursor,
        count,
        start: getListWindowStart(rows, cursor, count),
      });
    }
  }
}
const key: Parameters<typeof updateSelectorQuery>[2] = {
  upArrow: false,
  downArrow: false,
  leftArrow: false,
  rightArrow: false,
  pageDown: false,
  pageUp: false,
  home: false,
  end: false,
  return: false,
  escape: false,
  ctrl: false,
  shift: false,
  tab: false,
  backspace: false,
  delete: false,
  meta: false,
  super: false,
  hyper: false,
  capsLock: false,
  numLock: false,
};
const queries = [
  "",
  "a",
  "\r\n",
  "👨‍👩‍👧",
  "👩🏾‍💻",
  "雪\t\t❄️",
  "\x1b[<1;2;3M",
  "[<1;2;3M",
  "\x00",
  "é",
].map((input) => ({
  input,
  append: updateSelectorQuery("a", input, key),
  remove: updateSelectorQuery(input, "", { ...key, backspace: true }),
}));
let question:
  Parameters<Parameters<typeof requestProjectTrust>[0]>[0][number] | undefined;
await requestProjectTrust(
  ([q]) => {
    question = q;
    return Promise.resolve({});
  },
  {
    cwd: "/tmp/雪",
    identity: "id",
    fingerprint: "hash",
    changed: false,
    manifest: (["skills", "config", "skills"] as const).map((kind, i) => ({
      kind,
      path: String(i),
      digest: String(i),
    })),
  },
);
const summary = {
  agentActiveMs: 10000,
  cacheCreationTokens: 2000,
  cacheReadTokens: 8000,
  failedToolCalls: 1,
  inputTokens: 2000,
  outputTokens: 500,
  sessionId: "muuxygb5-4929a904",
  startedAt: 1000,
  successfulToolCalls: 3,
  toolTimeMs: 4000,
  latestVersion: "999.0.0",
};
const markdown = [
  "a\nb",
  "a  \nb",
  "first  second   third",
  "| a | b |\n|---|---|\n|1|2|",
  "**Hello** world, 汉字",
  "a<br />b",
  "- [x] done\n- [ ] undone",
].flatMap((source) =>
  [10, 22, 40, 80].map((width) => ({
    source,
    width,
    expected: plainTerminalText(renderMarkdown(source, width)),
  })),
);
const summaries = [1, 2, 3, 10, 20, 40, 80, 160].map((columns) => ({
  columns,
  expected: renderInteractionSummary(summary, {
    columns,
    endedAt: 16000,
    color: false,
  }),
}));
const previews = [
  "Bash",
  "PowerShell",
  "bash",
  "BashExtra",
  "Grep",
  "Glob",
  "FindFile",
  "List",
  "EditFile",
  "ApplyPatch",
  "AskUserQuestion",
  "ReadFile",
].flatMap((name) =>
  Array.from({ length: 96 }, (_, i) => i + 1).flatMap((width) =>
    [
      [
        "+   1  new",
        "-   1  old",
        "++ neutral",
        "",
        ...Array.from({ length: 21 }, (_, i) => "雪 " + String(i)),
      ].join("\n") + "\n",
      "+ 123 new\n- 124 old\n".repeat(15),
      "ab\t雪\tcd\r\n\x1b]52;c;clipboard\x1b\\ok\x1b[38:2:1:2:3m!\x1b[0m\n",
    ].map((text) => ({
      name,
      width,
      text,
      expected: plainTerminalText(formatToolOutputPreview(name, text, width)),
    })),
  ),
);
const layouts = Array.from({ length: 96 }, (_, i) => i + 1).map((width) => {
  const lines = [
    "ab🌏c",
    "e\u0301\t雪",
    "👩‍💻x",
    "[Image #1]",
    "x".repeat(96),
    "",
  ];
  return {
    lines,
    width,
    rows: layoutInputRows(lines, width).map((row) =>
      row.cells.map((cell) => cell.text),
    ),
  };
});
const labels = [1, 18, 44, 96].flatMap((width) =>
  [0, 1, 6, 7, 4096].map((depth) => {
    const row = {
      depth,
      label: "新分支",
      detail: "",
      id: "e",
      folded: depth > 1,
      hasChildren: depth !== 1,
      onCurrentPath: true,
      current: false,
    };
    return { row, width, expected: sessionTreeLabel(row, width) };
  }),
);
console.log(
  JSON.stringify({
    palettes: PALETTES,
    modeDisplay: MODE_DISPLAY,
    cycle: PERMISSION_MODE_CYCLE,
    previews,
    layouts,
    labels,
    summary,
    summaries,
    markdown,
    commands,
    definitions: registry.listCommands().map((command) => ({
      name: command.name,
      type: command.type,
      description: command.description,
      agent: command.agent,
      steerable: isSteerableCommand(command),
    })),
    cases,
    templates,
    preferences,
    frames,
    windows,
    queries,
    question,
  }),
);
