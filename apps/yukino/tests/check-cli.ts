import {
  CliUsageError,
  parseCliArgs,
} from "../../../packages/yukino/src/cli.ts";

const cases = [
  [],
  ["-h"],
  ["--help"],
  ["-v"],
  ["--version"],
  ["update"],
  ["update", "--help"],
  ["update", "--tag="],
  ["update", "--tag=a", "--tag=b"],
  ["--"],
  ["--", "--remote", "extra"],
  ["-p", "--literal"],
  ["--model", "a", "--model=b"],
  ["--resume"],
  ["--remote"],
  ["--remote", "9000"],
  ["--a2a"],
  ["--a2a=127.0.0.1:9000"],
  ["--remote", "--a2a"],
  ["--remote", "--rpc"],
  ["--a2a", "--rpc"],
  ["--remote", "--resume"],
  ["--a2a", "--resume"],
  ["-p"],
  ["-p", ""],
  ["--unknown"],
  ["-p", "x", "y"],
];
const shared = [
  ["--config", "config.yaml", "--cwd", "/tmp/雪"],
  ["--provider", "local", "--model", "test", "--thinking", "high"],
  ["--trust-project"],
  ["--no-project-resources"],
  ["--trust-project", "--no-project-resources"],
  ["--permission-mode", "plan"],
  ["--permission-mode", "invalid"],
  ["--thinking", "invalid"],
  ["--model"],
];
const sessions = [
  ["--resume", "session"],
  ["--session", "session"],
  ["--continue"],
  ["--continue", "--cwd", "/tmp/project"],
  ["--continue", "--no-persist"],
  ["--resume", "a", "--session", "b"],
  ["--session", "a", "--continue"],
];
const headless = [
  ["--no-tools"],
  ["--no-persist"],
  ["--no-persist", "--session", "a"],
  ["--tools", "ReadFile, Grep,ReadFile", "--exclude-tools", "Bash"],
  ["--tools", "ReadFile,,Grep"],
  ["--tools", "ReadFile", "--no-tools"],
  ["--system-prompt", "base"],
  [
    "--system-prompt-file",
    "base.txt",
    "--append-system-prompt-file",
    "more.txt",
  ],
  ["--system-prompt", "a", "--system-prompt-file", "b"],
  ["--name", "session"],
  ["--output-format", "stream-json"],
  ["--output-format", "invalid"],
  ["--resume"],
];
for (const mode of [
  [],
  ["--rpc"],
  ["--remote"],
  ["--a2a"],
  ["-p", "next"],
  ["--stdin"],
]) {
  for (const args of [
    ...shared,
    ...sessions,
    ...headless,
    ["--attachment", "example.txt"],
  ]) {
    cases.push([...mode, ...args]);
  }
}
cases.push(
  ["-p", "-", "--attachment", "one.txt", "--attachment", "two.png"],
  ["--rpc", "--stdin"],
  ["--rpc", "-p", "task"],
  ["--output-format", "text"],
);
const flags: [string, ...string[]][] = [
  ["-p", "data"],
  ["--rpc"],
  ["--remote"],
  ["--a2a"],
  ["--resume"],
  ["--resume", "s"],
  ["--continue"],
  ["--session", "s"],
  ["--cwd", "dir"],
  ["--config", "cfg"],
  ["--provider", "local"],
  ["--model", "test"],
  ["--thinking", "low"],
  ["--name", "example"],
  ["--no-persist"],
  ["--tools", "ReadFile"],
  ["--exclude-tools", "Bash"],
  ["--no-tools"],
  ["--system-prompt", "base"],
  ["--system-prompt-file", "a"],
  ["--append-system-prompt-file", "b"],
  ["--attachment", "file"],
  ["--stdin"],
  ["--permission-mode", "plan"],
  ["--yolo"],
  ["--trust-project"],
  ["--no-project-resources"],
  ["--output-format", "text"],
];
for (const a of flags) {
  for (const b of flags) {
    cases.push([...a, ...b]);
  }
  const [flag, value] = a;
  if (value) {
    cases.push([flag + "=" + value], [flag, ""], [flag], [flag, "--help"]);
  } else {
    cases.push([flag + "=x"]);
  }
}
cases.push(
  ["-pdata"],
  ["-p-"],
  ["--", "update"],
  ["update", "--"],
  ["--cwd", "dir", "update", "--tag=next"],
  ["--", "-p", "hi"],
  ["--cwd", "dir", "update"],
  ["--resume", "-"],
  ["--remote", "-"],
  ["-"],
  ["--tools", "x", "--tools", "y"],
  ["--tools", "x", "--no-tools"],
  ["--no-tools", "--tools", "x"],
);
function tools(names?: string[]) {
  return names && Object.fromEntries(names.map((name) => [name, true]));
}
function expected(argv: string[]) {
  try {
    const mode = parseCliArgs(argv);
    if (!("options" in mode) || !mode.options) {
      return mode;
    }
    const {
      sessionId,
      cwd,
      continue: resumeLatest,
      persist,
      tools: allowed,
      excludeTools,
      ...options
    } = mode.options;
    return {
      ...mode,
      sessionId,
      cwd,
      continue: resumeLatest,
      print: {
        ...options,
        noPersist: persist === false,
        tools: tools(allowed),
        excludeTools: tools(excludeTools),
      },
    };
  } catch (error) {
    if (error instanceof CliUsageError) {
      return null;
    }
    throw error;
  }
}
process.stdout.write(
  JSON.stringify(
    [
      ...new Map(cases.map((argv) => [JSON.stringify(argv), argv])).values(),
    ].map((argv) => ({ argv, expected: expected(argv) })),
  ),
);
