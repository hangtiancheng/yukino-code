import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { format } from "prettier";

import { buildOpenAIInput } from "../../../packages/yukino/src/llm/openai.ts";
import { ComputerUseTool } from "../../../packages/yukino/src/tools/computer-use.ts";
import {
  MACOS_SNIPPET,
  WINDOWS_PWSH_ACTION_SNIPPET,
  WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
  WINDOWS_PWSH_SNIPPET,
} from "../../../packages/yukino/src/tools/snippets.ts";

import { root, syncFile } from "./generated-file.ts";
import { computerInputs, openaiInputs } from "./reference-inputs.ts";

const digest = (source: string): string =>
  createHash("sha256")
    .update(readFileSync(join(root, "packages/yukino/src", source)))
    .digest("hex");

const json = (data: unknown) =>
  format(JSON.stringify(data, null, 2), { parser: "json" });

syncFile(
  "openai",
  await json({
    sha256: digest("llm/openai.ts"),
    cases: openaiInputs.map((messages) => ({
      messages,
      expected: buildOpenAIInput(messages),
    })),
  }),
);

const cases = [];
for (const input of computerInputs) {
  const calls: { command: string; args: readonly string[] }[] = [];
  const tool = new ComputerUseTool({
    platform: "linux",
    runCommand(command, args) {
      calls.push({ command, args });
      return Promise.resolve({
        code: 0,
        stdout: Buffer.from(
          args[0] === "getmouselocation" ? "X=40\nY=60\n" : "",
        ),
        stderr: "",
      });
    },
  });
  const result = await tool.execute({ cwd: tmpdir() }, input);
  cases.push({ input, calls, result });
}

const files = ["computer-use.ts", "snippets.ts", "constants.ts", "prompts.ts"];
syncFile(
  "actions",
  await json({
    sha256: Object.fromEntries(
      files.map((file) => [file, digest(`tools/${file}`)]),
    ),
    cases,
  }),
);

const schema = new ComputerUseTool({ platform: "linux" }).schema().input_schema;
const sortedSchema = JSON.stringify(
  schema,
  (_key, value: unknown) =>
    value && typeof value === "object" && !Array.isArray(value)
      ? Object.fromEntries(
          Object.entries(value).sort(([a], [b]) =>
            a < b ? -1 : a > b ? 1 : 0,
          ),
        )
      : value,
  2,
);
syncFile("schema", await format(sortedSchema, { parser: "json" }));
syncFile("mac", MACOS_SNIPPET.trim() + "\n");
syncFile("action", WINDOWS_PWSH_ACTION_SNIPPET.trim() + "\n");
syncFile("compile", WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET.trim() + "\n");
syncFile("screenshot", WINDOWS_PWSH_SNIPPET.trim() + "\n");
