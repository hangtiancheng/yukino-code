import { access, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname } from "node:path";

import { Ajv2020 } from "ajv/dist/2020.js";
import sharp from "sharp";
import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

import { runExitCleanups } from "@/bootstrap/exit-cleanup.js";
import { createToolRegistry } from "@/bootstrap/tool-registry.js";
import { ConversationManager } from "@/conversation/index.js";
import { AnthropicClient } from "@/llm/anthropic.js";
import { OpenAIClient } from "@/llm/openai.js";
import { extractContent } from "@/permissions/index.js";
import { filterToolsForAgent } from "@/subagent/tool-filter.js";
import { TaskList } from "@/todo/index.js";
import { ComputerUseTool } from "@/tools/computer-use.js";
import { ToolRegistry } from "@/tools/registry.js";
import {
  WINDOWS_PWSH_ACTION_SNIPPET,
  WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
  WINDOWS_PWSH_SNIPPET,
  WINDOWS_CSHARP_SNIPPET,
} from "@/tools/snippets.js";
import type { ToolContext } from "@/tools/types.js";
import { asRecord } from "@/utils/index.js";

const context: ToolContext = { cwd: tmpdir() };

afterEach(() => {
  runExitCleanups();
  vi.unstubAllGlobals();
});

describe("ComputerUseTool", () => {
  it("compiles with explicit desktop references and a correctly sized Win32 input union", () => {
    expect(WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET).toContain(
      "-ReferencedAssemblies System.Drawing, System.Windows.Forms",
    );
    expect(WINDOWS_CSHARP_SNIPPET).toContain(
      "[FieldOffset(0)] public MOUSEINPUT mouse;",
    );
    for (const snippet of [
      WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
      WINDOWS_PWSH_ACTION_SNIPPET,
      WINDOWS_PWSH_SNIPPET,
    ]) {
      expect(snippet).toContain(
        "[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding",
      );
    }
  });
  it("exposes Anthropic actions and OpenAI aliases through one custom schema", () => {
    const tool = new ComputerUseTool({
      platform: "linux",
      environment: "browser",
    });
    const schema = tool.schema();
    const action = schema.input_schema.properties.action;

    expect(tool.name).toBe("ComputerUse");
    expect(tool.category).toBe("command");
    expect(tool.deferred).toBe(false);
    expect(tool.isConcurrencySafe({ action: "screenshot" })).toBe(false);
    expect(action).toMatchObject({ type: "string" });
    expect(action).toHaveProperty(
      "enum",
      expect.arrayContaining([
        "left_click",
        "zoom",
        "click",
        "drag",
        "keypress",
      ]),
    );
    expect(tool.description).toContain("browser");
  });

  it("rejects invalid action arguments without invoking the host", async () => {
    const runCommand = vi.fn(() =>
      Promise.resolve({ code: 0, stdout: Buffer.alloc(0), stderr: "" }),
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const result = await tool.execute(context, { action: "left_click" });

    expect(result.isError).toBe(true);
    expect(result.output).toContain("requires coordinate or x and y");
    expect(runCommand).not.toHaveBeenCalled();
  });

  it("compiles the Windows helper once and runs every action in its own process", async () => {
    const calls: {
      args: readonly string[];
      command: string;
      options?: {
        env?: NodeJS.ProcessEnv;
        signal?: AbortSignal;
        timeoutMs?: number;
      };
    }[] = [];
    const runCommand = vi.fn(
      (
        command: string,
        args: readonly string[],
        options?: {
          env?: NodeJS.ProcessEnv;
          signal?: AbortSignal;
          timeoutMs?: number;
        },
      ) => {
        calls.push({ command, args, options });
        return Promise.resolve({
          code: 0,
          stdout: Buffer.alloc(0),
          stderr: "",
        });
      },
    );
    const controller = new AbortController();
    const windowsContext = { ...context, abortSignal: controller.signal };
    const tool = new ComputerUseTool({ platform: "win32", runCommand });

    const first = await tool.execute(windowsContext, {
      action: "mouse_move",
      coordinate: [10, 20],
    });
    const second = await tool.execute(windowsContext, {
      action: "key",
      keys: ["CTRL", "S"],
    });

    expect(first.isError).toBe(false);
    expect(second.isError).toBe(false);
    expect(calls).toHaveLength(3);
    expect(calls.map(({ args }) => args.at(-1))).toEqual([
      WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
      WINDOWS_PWSH_ACTION_SNIPPET,
      WINDOWS_PWSH_ACTION_SNIPPET,
    ]);
    for (const call of calls) {
      expect(call.command).toBe("powershell.exe");
      expect(call.args.slice(0, 4)).toEqual([
        "-NoProfile",
        "-NonInteractive",
        "-Sta",
        "-Command",
      ]);
      expect(call.options?.signal).toBe(controller.signal);
    }
    const assemblyPath = z
      .string()
      .parse(calls[0]?.options?.env?.YUKINO_COMPUTER_ASSEMBLY);
    expect(calls[0]?.options?.timeoutMs).toBe(120_000);
    expect(calls.slice(1).map(({ options }) => options?.timeoutMs)).toEqual([
      15_000, 15_000,
    ]);
    expect(
      calls
        .slice(1)
        .map(({ options }) => options?.env?.YUKINO_COMPUTER_ASSEMBLY),
    ).toEqual([assemblyPath, assemblyPath]);
  });

  it("cleans up and retries Windows helper compilation after failure", async () => {
    const calls: {
      args: readonly string[];
      options?: { env?: NodeJS.ProcessEnv };
    }[] = [];
    const runCommand = vi.fn(
      (
        _command: string,
        args: readonly string[],
        options?: { env?: NodeJS.ProcessEnv },
      ) => {
        calls.push({ args, options });
        return Promise.resolve(
          calls.length === 1
            ? {
                code: 1,
                stdout: Buffer.alloc(0),
                stderr: "compile failed",
              }
            : { code: 0, stdout: Buffer.alloc(0), stderr: "" },
        );
      },
    );
    const tool = new ComputerUseTool({ platform: "win32", runCommand });

    const failed = await tool.execute(context, {
      action: "mouse_move",
      coordinate: [10, 20],
    });
    const failedAssemblyPath = z
      .string()
      .parse(calls[0]?.options?.env?.YUKINO_COMPUTER_ASSEMBLY);

    expect(failed.isError).toBe(true);
    expect(failed.output).toContain("compile failed");
    await expect(access(dirname(failedAssemblyPath))).rejects.toMatchObject({
      code: "ENOENT",
    });

    const retried = await tool.execute(context, {
      action: "key",
      keys: ["ENTER"],
    });
    const retriedAssemblyPath = z
      .string()
      .parse(calls[1]?.options?.env?.YUKINO_COMPUTER_ASSEMBLY);

    expect(retried.isError).toBe(false);
    expect(calls.map(({ args }) => args.at(-1))).toEqual([
      WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
      WINDOWS_PWSH_COMPILE_CSHARP_SNIPPET,
      WINDOWS_PWSH_ACTION_SNIPPET,
    ]);
    expect(retriedAssemblyPath).not.toBe(failedAssemblyPath);
    expect(calls[2]?.options?.env?.YUKINO_COMPUTER_ASSEMBLY).toBe(
      retriedAssemblyPath,
    );
  });

  it("normalizes OpenAI click actions for the Linux backend", async () => {
    const runCommand = vi.fn(() =>
      Promise.resolve({ code: 0, stdout: Buffer.alloc(0), stderr: "" }),
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const result = await tool.execute(context, {
      action: "click",
      button: "right",
      x: 20,
      y: 30,
    });

    expect(result.isError).toBe(false);
    expect(runCommand).toHaveBeenNthCalledWith(
      1,
      "xdotool",
      ["mousemove", "--sync", "20", "30"],
      expect.objectContaining({}),
    );
    expect(runCommand).toHaveBeenNthCalledWith(
      2,
      "xdotool",
      ["click", "--repeat", "1", "--delay", "80", "3"],
      expect.objectContaining({}),
    );
  });

  it("terminates xdotool options before model-provided key names", async () => {
    const runCommand = vi.fn(() =>
      Promise.resolve({ code: 0, stdout: Buffer.alloc(0), stderr: "" }),
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    expect(
      (
        await tool.execute(context, {
          action: "key",
          keys: ["--clearmodifiers"],
        })
      ).isError,
    ).toBe(false);
    expect(
      (
        await tool.execute(context, {
          action: "hold_key",
          keys: ["--sync"],
          duration: 0,
        })
      ).isError,
    ).toBe(false);

    expect(runCommand).toHaveBeenNthCalledWith(
      1,
      "xdotool",
      ["key", "--", "--clearmodifiers"],
      expect.objectContaining({}),
    );
    expect(runCommand).toHaveBeenNthCalledWith(
      2,
      "xdotool",
      ["keydown", "--", "--sync"],
      expect.objectContaining({}),
    );
    expect(runCommand).toHaveBeenNthCalledWith(
      3,
      "xdotool",
      ["keyup", "--", "--sync"],
      expect.objectContaining({}),
    );
  });

  it("exposes the OpenAI batch contract alongside Anthropic fields", () => {
    const tool = new ComputerUseTool({ platform: "linux" });
    const schema = tool.schema();

    expect(schema.input_schema.properties.actions).toMatchObject({
      type: "array",
      minItems: 1,
    });
    expect(schema.input_schema.properties.pendingSafetyChecks).toMatchObject({
      type: "array",
    });
    expect(schema.input_schema.properties.status).toHaveProperty("enum", [
      "in_progress",
      "completed",
      "incomplete",
    ]);
    expect(schema.input_schema.required ?? []).toEqual([]);
  });

  it("generates tool schemas accepted by modern JSON Schema validators", () => {
    const ajv = new Ajv2020({ strict: false });
    const registry = createToolRegistry(new TaskList());
    for (const tool of registry.listTools()) {
      expect(ajv.validateSchema(tool.schema().input_schema), tool.name).toBe(
        true,
      );
    }
    const schema = registry.get("ComputerUse")?.schema().input_schema;
    for (const [field, length] of [
      ["coordinate", 2],
      ["start_coordinate", 2],
      ["region", 4],
    ] as const) {
      expect(schema?.properties[field]).toMatchObject({
        type: "array",
        items: { type: "integer", minimum: 0 },
        minItems: length,
        maxItems: length,
      });
    }
  });

  it.each([
    { coordinate: [1] },
    { coordinate: [1, 2, 3] },
    { coordinate: [1, -1] },
    { coordinate: [1, "2"] },
    { start_coordinate: [1] },
    { region: [0, 0, 10] },
    { region: [0, 0, 10, 10, 20] },
  ])(
    "rejects malformed coordinate arrays before invoking the host: %j",
    async (args) => {
      const runCommand = vi.fn(() =>
        Promise.resolve({ code: 0, stdout: Buffer.alloc(0), stderr: "" }),
      );
      const tool = new ComputerUseTool({ platform: "linux", runCommand });
      const result = await tool.execute(context, {
        action: "left_click",
        ...args,
      });
      expect(result.isError).toBe(true);
      expect(runCommand).not.toHaveBeenCalled();
    },
  );

  it("serializes one schema for the anthropic, openai, and openai-compat protocols", () => {
    const registry = new ToolRegistry();
    registry.register(new ComputerUseTool({ platform: "linux" }));

    expect(registry.getAllSchemas("anthropic")[0]).toMatchObject({
      name: "ComputerUse",
      type: "custom",
      input_schema: { type: "object" },
    });
    expect(registry.getAllSchemas("openai")[0]).toMatchObject({
      type: "function",
      name: "ComputerUse",
      parameters: { type: "object" },
    });
    expect(registry.getAllSchemas("openai-compat")[0]).toMatchObject({
      type: "function",
      function: { name: "ComputerUse" },
    });
  });

  it("sends ComputerUse as a function through the Responses SDK", async () => {
    let request: Record<string, unknown> = {};
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: unknown, init: RequestInit) => {
        request = asRecord(JSON.parse(z.string().parse(init.body)));
        return Promise.resolve(
          new Response(
            `event: response.completed\ndata: ${JSON.stringify({
              type: "response.completed",
              sequence_number: 0,
              response: {
                id: "resp_test",
                status: "completed",
                usage: { input_tokens: 1, output_tokens: 1 },
              },
            })}\n\n`,
            { headers: { "content-type": "text/event-stream" } },
          ),
        );
      }),
    );
    const registry = new ToolRegistry();
    registry.register(new ComputerUseTool({ platform: "linux" }));
    const conversation = new ConversationManager();
    conversation.addUserMessage("take a screenshot");
    const client = new OpenAIClient(
      {
        name: "test",
        protocol: "openai",
        base_url: "https://example.invalid",
        api_key: "test",
        model: "test",
      },
      "system",
    );

    for await (const _event of client.stream(
      conversation,
      registry.getAllSchemas("openai"),
    )) {
      // drain
    }

    const tools = z
      .array(z.record(z.string(), z.unknown()))
      .parse(request.tools);
    expect(tools).toHaveLength(1);
    expect(tools[0]).toMatchObject({
      type: "function",
      name: "ComputerUse",
      parameters: { type: "object" },
    });
  });

  it("sends ComputerUse as a custom tool to the official Anthropic endpoint", async () => {
    let request: Record<string, unknown> = {};
    let betaHeader = "";
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: unknown, init: RequestInit) => {
        request = asRecord(JSON.parse(z.string().parse(init.body)));
        betaHeader = new Headers(init.headers).get("anthropic-beta") ?? "";
        const events = [
          {
            type: "message_start",
            message: {
              id: "msg_test",
              type: "message",
              role: "assistant",
              model: "test",
              content: [],
              stop_reason: null,
              stop_sequence: null,
              usage: { input_tokens: 1, output_tokens: 0 },
            },
          },
          {
            type: "message_delta",
            delta: { stop_reason: "end_turn", stop_sequence: null },
            usage: { output_tokens: 1 },
          },
          { type: "message_stop" },
        ];
        return Promise.resolve(
          new Response(
            events
              .map(
                (event) =>
                  `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`,
              )
              .join(""),
            { headers: { "content-type": "text/event-stream" } },
          ),
        );
      }),
    );
    const registry = new ToolRegistry();
    registry.register(new ComputerUseTool({ platform: "linux" }));
    const conversation = new ConversationManager();
    conversation.addUserMessage("take a screenshot");
    const client = new AnthropicClient(
      {
        name: "test",
        protocol: "anthropic",
        base_url: "https://api.anthropic.com",
        api_key: "test",
        model: "test",
      },
      "system",
    );

    for await (const _event of client.stream(
      conversation,
      registry.getAllSchemas("anthropic"),
    )) {
      // drain
    }

    const tools = z
      .array(z.record(z.string(), z.unknown()))
      .parse(request.tools);
    expect(tools).toHaveLength(1);
    expect(tools[0]).toMatchObject({
      type: "custom",
      name: "ComputerUse",
      input_schema: { type: "object" },
    });
    expect(betaHeader).toBe("");
  });

  it("uses legacy custom tools for third-party Anthropic-compatible endpoints", async () => {
    let request: Record<string, unknown> = {};
    let betaHeader = "";
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: unknown, init: RequestInit) => {
        request = asRecord(JSON.parse(z.string().parse(init.body)));
        betaHeader = new Headers(init.headers).get("anthropic-beta") ?? "";
        const events = [
          {
            type: "message_start",
            message: {
              id: "msg_test",
              type: "message",
              role: "assistant",
              model: "test",
              content: [],
              stop_reason: null,
              stop_sequence: null,
              usage: { input_tokens: 1, output_tokens: 0 },
            },
          },
          {
            type: "message_delta",
            delta: { stop_reason: "end_turn", stop_sequence: null },
            usage: { output_tokens: 1 },
          },
          { type: "message_stop" },
        ];
        return Promise.resolve(
          new Response(
            events
              .map(
                (event) =>
                  `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`,
              )
              .join(""),
            { headers: { "content-type": "text/event-stream" } },
          ),
        );
      }),
    );
    const registry = new ToolRegistry();
    registry.register(new ComputerUseTool({ platform: "linux" }));
    const conversation = new ConversationManager();
    conversation.addUserMessage("take a screenshot");
    const client = new AnthropicClient(
      {
        name: "deepseek",
        protocol: "anthropic",
        base_url: "https://api.deepseek.com/anthropic",
        api_key: "test",
        model: "deepseek-flash",
      },
      "system",
    );

    for await (const _event of client.stream(
      conversation,
      registry.getAllSchemas("anthropic"),
    )) {
      // drain
    }

    const tools = z
      .array(z.record(z.string(), z.unknown()))
      .parse(request.tools);
    expect(tools).toHaveLength(1);
    expect(tools[0]).toMatchObject({
      name: "ComputerUse",
      input_schema: { type: "object" },
    });
    expect(tools[0]?.type).toBeUndefined();
    expect(betaHeader).toBe("");
  });

  it("runs an OpenAI-style batch in order and returns the post-batch screenshot", async () => {
    const png = await sharp({
      create: { width: 800, height: 600, channels: 4, background: "#0a141e" },
    })
      .png()
      .toBuffer();
    const calls: { command: string; args: readonly string[] }[] = [];
    const runCommand = vi.fn(
      async (command: string, args: readonly string[]) => {
        calls.push({ command, args });
        if (command === "gnome-screenshot") {
          const outputPath = args[1];
          if (!outputPath) {
            throw new Error("missing screenshot path");
          }
          await writeFile(outputPath, png);
        }
        return { code: 0, stdout: Buffer.alloc(0), stderr: "" };
      },
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const result = await tool.execute(context, {
      actions: [
        { type: "move", x: 10, y: 20 },
        { type: "click", button: "right", x: 30, y: 40 },
        { type: "screenshot" },
      ],
      status: "in_progress",
      pendingSafetyChecks: [{ id: "check_1", code: "navigation" }],
    });

    expect(result.isError).toBe(false);
    expect(calls[0]).toEqual({
      command: "xdotool",
      args: ["mousemove", "--sync", "10", "20"],
    });
    expect(calls[1]).toEqual({
      command: "xdotool",
      args: ["mousemove", "--sync", "30", "40"],
    });
    expect(calls[2]).toEqual({
      command: "xdotool",
      args: ["click", "--repeat", "1", "--delay", "80", "3"],
    });
    expect(calls[3]?.command).toBe("gnome-screenshot");
    expect(result.contentBlocks?.[0]).toMatchObject({
      type: "image",
      source: { type: "base64", media_type: "image/png" },
    });
    expect(result.output).toContain(
      "Executed 3 action(s): move, click, screenshot.",
    );
    expect(result.output).toContain("Status: in_progress.");
    expect(result.output).toContain("Acknowledged safety checks: check_1.");
  });

  it("takes a follow-up screenshot when the batch has none", async () => {
    const png = await sharp({
      create: { width: 800, height: 600, channels: 4, background: "#0a141e" },
    })
      .png()
      .toBuffer();
    const commands: string[] = [];
    const runCommand = vi.fn(
      async (command: string, args: readonly string[]) => {
        commands.push(command);
        if (command === "gnome-screenshot" && args[1]) {
          await writeFile(args[1], png);
        }
        return { code: 0, stdout: Buffer.alloc(0), stderr: "" };
      },
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const result = await tool.execute(context, {
      actions: [{ type: "keypress", keys: ["ctrl", "s"] }],
    });

    expect(result.isError).toBe(false);
    expect(commands).toContain("xdotool");
    expect(commands.at(-1)).toBe("gnome-screenshot");
    expect(result.contentBlocks?.[0]).toMatchObject({ type: "image" });
    expect(result.output).toContain("Executed 1 action(s): keypress.");
  });

  it("stops at the first failing action in a batch", async () => {
    const runCommand = vi.fn(() =>
      Promise.resolve({ code: 0, stdout: Buffer.alloc(0), stderr: "" }),
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const result = await tool.execute(context, {
      actions: [{ type: "click" }, { type: "screenshot" }],
    });

    expect(result.isError).toBe(true);
    expect(result.output).toContain("Error at actions[0] (click)");
    expect(runCommand).not.toHaveBeenCalled();
  });

  it("rejects mixing or omitting both call styles", async () => {
    const tool = new ComputerUseTool({ platform: "linux" });

    const both = await tool.execute(context, {
      action: "screenshot",
      actions: [{ type: "screenshot" }],
    });
    expect(both.isError).toBe(true);
    expect(both.output).toContain("not both");

    const neither = await tool.execute(context, {});
    expect(neither.isError).toBe(true);
    expect(neither.output).toContain("is required");
  });

  it("returns screenshots as image tool-result blocks and scales later coordinates", async () => {
    const png = await sharp({
      create: {
        width: 2_000,
        height: 1_000,
        channels: 4,
        background: "#0a141e",
      },
    })
      .png()
      .toBuffer();
    const calls: { command: string; args: readonly string[] }[] = [];
    const runCommand = vi.fn(
      async (command: string, args: readonly string[]) => {
        calls.push({ command, args });
        if (command === "gnome-screenshot") {
          const outputPath = args[1];
          if (!outputPath) {
            throw new Error("missing screenshot path");
          }
          await writeFile(outputPath, png);
        }
        return { code: 0, stdout: Buffer.alloc(0), stderr: "" };
      },
    );
    const tool = new ComputerUseTool({ platform: "linux", runCommand });

    const screenshot = await tool.execute(context, { action: "screenshot" });
    expect(screenshot.isError).toBe(false);
    expect(screenshot.output).toContain("Screenshot 1366x683");
    expect(screenshot.contentBlocks?.[0]).toMatchObject({
      type: "image",
      source: { type: "base64", media_type: "image/png" },
    });

    const zoom = await tool.execute(context, {
      action: "zoom",
      region: [0, 0, 683, 342],
    });
    expect(zoom.isError).toBe(false);
    const block = zoom.contentBlocks?.[0];
    if (block?.type !== "image" || block.source.type !== "base64") {
      throw new Error("Expected an image block");
    }
    const cropped = await sharp(
      Buffer.from(block.source.data, "base64"),
    ).metadata();
    expect(cropped.width).toBe(1000);
    expect(cropped.height).toBe(501);

    await tool.execute(context, {
      action: "mouse_move",
      coordinate: [683, 342],
    });
    expect(calls.at(-1)).toEqual({
      command: "xdotool",
      args: ["mousemove", "--sync", "1000", "501"],
    });
  });
});

describe("ComputerUse availability", () => {
  it("registers for main agents and filters from all subagent registry paths", () => {
    const main = createToolRegistry(new TaskList());
    expect(main.get("ComputerUse")).toBeInstanceOf(ComputerUseTool);

    const filtered = filterToolsForAgent(main, ["*"], undefined, false);
    expect(filtered.get("ComputerUse")).toBeUndefined();

    const forked = filterToolsForAgent(main, undefined, undefined, false);
    expect(forked.get("ComputerUse")).toBeUndefined();
  });

  it("scopes permission rules to the requested action", () => {
    expect(extractContent("ComputerUse", { action: "screenshot" })).toBe(
      "screenshot",
    );
  });

  it("summarizes batched OpenAI-style actions for permission rules", () => {
    expect(
      extractContent("ComputerUse", {
        actions: [
          { type: "move", x: 1, y: 2 },
          { type: "click", x: 3, y: 4 },
        ],
      }),
    ).toBe("move,click");
  });

  it("does not leak through a manually assembled subagent registry", () => {
    const registry = new ToolRegistry();
    registry.register(new ComputerUseTool({ platform: "linux" }));

    expect(
      filterToolsForAgent(registry, undefined, undefined, false).listTools(),
    ).toEqual([]);
  });
});
