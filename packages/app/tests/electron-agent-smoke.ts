import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  mkdtemp,
  mkdir,
  readFile,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { _electron, expect, type ElectronApplication } from "@playwright/test";

import type { HistoryMessage } from "../src/shared/ipc-types";

async function run(): Promise<void> {
  const fixture = await realpath(
    await mkdtemp(join(tmpdir(), "yukino-native-agent-")),
  );
  const project = join(fixture, "project");
  const profile = join(fixture, "profile");
  const home = join(fixture, "home");
  await mkdir(join(home, ".yukino"), { recursive: true });
  await mkdir(join(project, ".agents", "skills", "native"), {
    recursive: true,
  });
  await mkdir(join(project, ".yukino", "workflows"), { recursive: true });
  execFileSync("git", ["init", "--quiet"], { cwd: project });
  await writeFile(
    join(project, ".yukino", "workflows", "fixture.js"),
    'log("Workflow ready"); return args;',
  );
  await writeFile(
    join(project, ".agents", "skills", "native", "SKILL.md"),
    "---\nname: native\ndescription: Native integration fixture\n---\nTest native integration.\n",
  );
  await mkdir(profile);
  await writeFile(
    join(profile, "state.json"),
    JSON.stringify({ cwd: project }),
  );
  let requests = 0;
  const providerInputs: string[] = [];
  const { promise: thirdResponse, resolve: releaseThirdResponse } =
    Promise.withResolvers<undefined>();
  const server = createServer((request, response) => {
    let input = "";
    request.setEncoding("utf8").on("data", (chunk: string) => {
      input += chunk;
    });
    request.on("end", () => {
      providerInputs.push(input);
      const requestNumber = ++requests;
      response.writeHead(200, { "content-type": "text/event-stream" });
      const event = (type: string, data: Record<string, unknown>): void => {
        response.write(
          `event: ${type}\ndata: ${JSON.stringify({ type, ...data })}\n\n`,
        );
      };
      event("message_start", {
        message: {
          id: `native-${requests}`,
          type: "message",
          role: "assistant",
          content: [],
          model: "native-fixture",
          stop_reason: null,
          stop_sequence: null,
          usage: { input_tokens: 5, output_tokens: 0 },
        },
      });
      if (requests === 1) {
        event("content_block_start", {
          index: 0,
          content_block: {
            type: "tool_use",
            id: "native-code",
            name: "CodeMode",
            input: {},
          },
        });
        const code =
          'const results = await Promise.all([tools.Bash({command:"printf native-one"}),tools.Bash({command:"printf native-two"})]); text(results.map((result)=>result.output)); await tools.WriteFile({file_path:"created.ts",content:"export const native = true;\\n"}); text("native-code-complete");';
        event("content_block_delta", {
          index: 0,
          delta: {
            type: "input_json_delta",
            partial_json: JSON.stringify({ code }),
          },
        });
        event("content_block_stop", { index: 0 });
        event("message_delta", {
          delta: { stop_reason: "tool_use", stop_sequence: null },
          usage: { output_tokens: 1 },
        });
      } else {
        event("content_block_start", {
          index: 0,
          content_block: { type: "text", text: "" },
        });
        event("content_block_delta", {
          index: 0,
          delta: { type: "text_delta", text: "Native agent completed." },
        });
        event("content_block_stop", { index: 0 });
        event("message_delta", {
          delta: { stop_reason: "end_turn", stop_sequence: null },
          usage: { output_tokens: 1 },
        });
      }
      const finish = (): void => {
        event("message_stop", {});
        response.end();
      };
      if (input.includes("Stop from monitor")) {
        return;
      }
      if (requestNumber === 3) {
        void thirdResponse.then(finish);
      } else {
        finish();
      }
    });
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const address = server.address();
  assert.ok(address && typeof address !== "string");
  await writeFile(
    join(home, ".yukino", "config.yaml"),
    `providers:\n  - name: Native fixture\n    protocol: anthropic\n    base_url: http://127.0.0.1:${address.port}\n    api_key: fixture-key\n    model: native-fixture\ncode_mode:\n  mode: on\nenable_memory: false\nsandbox:\n  enabled: false\nshell_command_prefix: export YUKINO_DESKTOP_SMOKE=ready\n`,
  );
  const launcher = join(fixture, "main.cjs");
  await writeFile(
    launcher,
    `const {app}=require("electron"); app.setPath("userData",${JSON.stringify(profile)}); require(${JSON.stringify(resolve(".vite/main/index.cjs"))});`,
  );
  const env = { ...process.env, HOME: home, USERPROFILE: home };
  let desktop: ElectronApplication | undefined;
  try {
    desktop = await _electron.launch({
      env,
      args: [...(process.getuid?.() === 0 ? ["--no-sandbox"] : []), launcher],
      timeout: 30000,
    });
    const page = await desktop.firstWindow();
    const approval = page.getByRole("dialog", {
      name: "Agent approval",
      exact: true,
    });
    await expect(approval).toBeVisible({ timeout: 20000 });
    await page.reload();
    await expect(approval).toBeVisible();
    await expect(approval.getByText(/Custom answer/)).toHaveCount(0);
    await approval.getByRole("button", { name: /^once/ }).click();
    await approval.getByRole("button", { name: "Submit answer" }).click();
    const initialized = await page.evaluate(() => window.electronApi.init());
    assert.ok(initialized.ok);
    await expect(page.getByText(/Trust project resources/)).toHaveCount(0);
    await page.evaluate(() => {
      window.electronApi.onEvent((event) => {
        if (event.type === "permission_request") {
          void window.electronApi.respondPermission(event.data.id, "allow");
        }
      });
    });
    await page.evaluate(() =>
      window.electronApi.send("Try CodeMode in the native desktop"),
    );
    const repeatedInit = await page.evaluate(async () => {
      const updates: string[] = [];
      const stop = window.electronApi.onEvent((event) =>
        updates.push(event.type),
      );
      try {
        const results = await Promise.all([
          window.electronApi.init(),
          window.electronApi.init(),
        ]);
        return {
          results,
          updates: updates.filter(
            (type) => type === "history" || type === "init_state",
          ),
        };
      } finally {
        stop();
      }
    });
    assert.deepEqual(repeatedInit.results, [initialized, initialized]);
    assert.deepEqual(repeatedInit.updates, []);
    await desktop.evaluate(({ dialog }, cwd) => {
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [cwd],
      });
    }, project);
    const sameProject = await page.evaluate(async () => ({
      selection: await window.electronApi.selectFolder(),
      session: await window.electronApi.init(),
    }));
    assert.deepEqual(sameProject.selection, { cwd: null });
    assert.deepEqual(sameProject.session, initialized);
    const listed = await page.evaluate(() => window.electronApi.listSessions());
    assert.ok(listed.some((session) => session.id === initialized.sessionId));
    const readHistory = (id: string) =>
      page.evaluate(async (id) => {
        const messages: HistoryMessage[][] = [];
        const historyReceived = Promise.withResolvers<undefined>();
        let timeout: number | undefined;
        const off = window.electronApi.onEvent((event) => {
          if (event.type === "history" && event.data.sessionId === id) {
            messages.push(event.data.messages);
            historyReceived.resolve(undefined);
          }
        });
        try {
          await window.electronApi.resumeSession(id);
          await Promise.race([
            historyReceived.promise,
            new Promise<never>((_, reject) => {
              timeout = window.setTimeout(() => {
                reject(new Error(`No history received for session ${id}`));
              }, 5000);
            }),
          ]);
          return { messages: messages[0], historyEvents: messages.length };
        } finally {
          window.clearTimeout(timeout);
          off();
        }
      }, id);
    const executed = await readHistory(initialized.sessionId);
    assert.equal(executed.historyEvents, 1);
    const executedCode = executed.messages
      .flatMap((message) => message.toolResults ?? [])
      .find((result) => result.toolUseId === "native-code");
    assert.equal(executedCode?.isError, false, executedCode?.content);
    assert.equal(requests, 2);
    assert.equal(
      (await readFile(join(project, "created.ts"), "utf8")).includes(
        "native = true",
      ),
      true,
    );
    const created = await page.evaluate(
      (cwd) => window.electronApi.workspaceRead(cwd, "created.ts"),
      project,
    );
    assert.equal(created.baseline, "");
    const fresh = await page.evaluate(() => window.electronApi.newSession());
    assert.notEqual(fresh.sessionId, initialized.sessionId);
    assert.equal(
      (await page.evaluate(() => window.electronApi.getAgentState())).sessionId,
      fresh.sessionId,
    );
    const history = await readHistory(initialized.sessionId);
    assert.equal(history.historyEvents, 1);
    const code = history.messages
      .flatMap((message) => message.toolResults ?? [])
      .find((result) => result.toolUseId === "native-code");
    assert.equal(code?.isError, false);
    assert.match(code?.content ?? "", /native-one/);
    assert.match(code?.content ?? "", /native-two/);
    assert.match(code?.content ?? "", /native-code-complete/);
    await page.evaluate(() =>
      window.electronApi.setPreferences(
        {
          code_mode: { mode: "only", inline_budget: 0 },
          display: { show_thinking: false, expanded_tools: true },
        },
        true,
      ),
    );
    await page.evaluate(() => window.electronApi.reloadResources());
    const state = await page.evaluate(() => window.electronApi.getAgentState());
    assert.equal(state.sessionId, initialized.sessionId);
    assert.equal(state.preferences.values.code_mode.mode, "only");
    assert.equal(state.preferences.values.display.show_thinking, false);
    assert.equal(JSON.stringify(state).includes("fixture-key"), false);
    await page.evaluate(() =>
      window.electronApi.send('! printf "$YUKINO_DESKTOP_SMOKE"'),
    );
    const shell = await readHistory(initialized.sessionId);
    assert.equal(shell.historyEvents, 1);
    assert.equal(
      shell.messages.findLast((message) => message.userBash)?.userBash?.output,
      "ready",
    );
    const destination = join(fixture, "session.jsonl");
    await desktop.evaluate(({ dialog }, filePath) => {
      dialog.showSaveDialog = async () => ({ canceled: false, filePath });
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [filePath],
      });
    }, destination);
    assert.equal(
      await page.evaluate(() =>
        window.electronApi.transferSession("export", {
          format: "jsonl",
          scope: "tree",
          redact: false,
        }),
      ),
      true,
    );
    assert.equal(
      await page.evaluate(() => window.electronApi.transferSession("import")),
      true,
    );
    assert.equal(
      requests,
      2,
      "Session import must not replay CodeMode or contact the provider",
    );
    const imported = await page.evaluate(() =>
      window.electronApi.getAgentState(),
    );
    assert.notEqual(imported.sessionId, initialized.sessionId);
    const otherProject = join(fixture, "other-project");
    await mkdir(otherProject);
    await desktop.evaluate(({ dialog }, cwd) => {
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [cwd],
      });
    }, otherProject);
    await page.evaluate(() => window.electronApi.selectFolder());
    const restore = page.evaluate(
      ({ id, cwd }) => window.electronApi.resumeSession(id, cwd),
      { id: initialized.sessionId, cwd: project },
    );
    const trustOnce = page.getByRole("button", { name: /^once/ });
    await Promise.race([
      restore.then(() => undefined),
      trustOnce.waitFor({ state: "visible" }),
    ]);
    if (await trustOnce.isVisible()) {
      await trustOnce.click();
      await page.getByRole("button", { name: "Submit answer" }).click();
    }
    const crossProject = await restore;
    assert.equal(crossProject.sessionId, initialized.sessionId);
    assert.equal(crossProject.cwd, project);
    assert.equal(crossProject.switchedCwd, true);
    assert.equal(
      (await page.evaluate(() => window.electronApi.getAgentState())).sessionId,
      initialized.sessionId,
    );
    assert.equal(
      requests,
      2,
      "Cross-project restore must not execute recorded work",
    );
    const opened = desktop.waitForEvent("window");
    await page.getByRole("button", { name: "Mini monitor" }).click();
    const monitor = await opened;
    await expect(monitor.getByRole("status")).toHaveText("Ready");
    await expect(monitor.getByText("project", { exact: true })).toBeVisible();
    assert.equal(await monitor.evaluate(() => "electronApi" in window), false);
    const commandLabel = () =>
      desktop?.evaluate(
        ({ Menu }) =>
          Menu.getApplicationMenu()?.getMenuItemById("commandCenter")?.label,
      );
    await expect.poll(commandLabel).toBe("Command center");
    await page.evaluate(() => {
      window.electronApi.openMonitor();
    });
    assert.equal(
      await desktop.evaluate(({ BrowserWindow, app }) => {
        if (!app.hasSingleInstanceLock()) {
          throw new Error("Missing single-instance lock");
        }
        return BrowserWindow.getAllWindows().length;
      }),
      2,
    );
    await page.evaluate(() => {
      window.electronApi.controlWindow("minimize");
    });
    await expect
      .poll(() =>
        desktop?.evaluate(({ BrowserWindow }) =>
          BrowserWindow.getAllWindows().some((w) => w.isMinimized()),
        ),
      )
      .toBe(true);
    await monitor.getByLabel("Show workspace").click();
    await expect
      .poll(() =>
        desktop?.evaluate(({ BrowserWindow }) =>
          BrowserWindow.getAllWindows().some((w) => w.isMinimized()),
        ),
      )
      .toBe(false);
    const picture = join(project, "test image.png");
    await writeFile(
      picture,
      Buffer.from(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
        "base64",
      ),
    );
    await desktop.evaluate(({ dialog }, path) => {
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [path],
      });
    }, picture);
    const input = page.getByRole("textbox", { name: "Task input" });
    await input.fill("Pause at the fixture response");
    await page.getByRole("button", { name: "Add files or images" }).click();
    const preview = page.getByRole("img", { name: "test image.png" });
    await expect(preview).toBeVisible();
    await input.press("Enter");
    await expect.poll(() => requests).toBe(3);
    assert.ok(providerInputs[2].includes("image/png"));
    await expect(input).toHaveValue("");
    await expect(input).toBeEditable();
    await expect(preview).toHaveCount(0);
    await page.evaluate(() =>
      window.electronApi.send("Recall before delivery", "followUp"),
    );
    const queued = await page.evaluate(() =>
      window.electronApi.getAgentState(),
    );
    assert.equal(queued.queue.length, 1);
    assert.equal(queued.queue[0].kind, "followUp");
    assert.equal(
      await page.evaluate(
        (id) => window.electronApi.cancelQueuedMessage(id),
        queued.queue[0].id,
      ),
      "Recall before delivery",
    );
    assert.deepEqual(
      (await page.evaluate(() => window.electronApi.getAgentState())).queue,
      [],
    );
    const transcript = page.getByLabel("Conversation messages");
    const pathPrompt = "/path/to/file inspect this";
    const skillPrompt = "/skill native verify steering";
    const followUpPrompt = "/ultra-code deliver this follow-up";
    await page.evaluate((text) => window.electronApi.send(text), pathPrompt);
    await page.evaluate((text) => window.electronApi.send(text), skillPrompt);
    await page.evaluate(
      (text) => window.electronApi.send(text, "followUp"),
      followUpPrompt,
    );
    const queue = page.getByRole("list", { name: "Queued messages" });
    await expect(queue).toContainText(pathPrompt);
    await expect(queue).toContainText(skillPrompt);
    await expect(queue).toContainText(followUpPrompt);
    await expect(
      transcript.getByText(followUpPrompt, { exact: true }),
    ).toHaveCount(0);
    await expect(monitor.getByText("3 queued")).toBeVisible();
    await monitor.reload();
    await expect(monitor.getByText("3 queued")).toBeVisible();
    await expect(monitor.getByRole("status")).toHaveText("Working…");
    await expect(monitor.locator("body")).not.toContainText(pathPrompt);
    await monitor.screenshot({ path: "test-results/electron-monitor.png" });
    releaseThirdResponse(undefined);
    await expect.poll(() => requests).toBe(5);
    assert.equal(
      requests,
      5,
      "The active request, combined steering and the accepted follow-up should reach the provider",
    );
    assert.ok(providerInputs[3].includes(pathPrompt));
    assert.ok(providerInputs[3].includes("Test native integration."));
    assert.ok(
      providerInputs[3].includes(
        "<skill-arguments>verify steering</skill-arguments>",
      ),
    );
    assert.ok(providerInputs[4].includes("Task: deliver this follow-up"));
    await expect(
      transcript.getByText(followUpPrompt, { exact: true }),
    ).toBeVisible();
    await expect(
      transcript.getByText("Recall before delivery", { exact: true }),
    ).toHaveCount(0);
    const request = await page.evaluate(
      async () => (await window.electronApi.getAgentState()).status.request,
    );
    assert.equal(request?.model, "native-fixture");
    assert.equal(request?.usage?.outputTokens, 1);

    await desktop.evaluate(
      async ({ clipboard, nativeImage, ClipboardItem }) => {
        const image = nativeImage
          .createFromBitmap(Buffer.from([0, 0, 255, 255]), {
            width: 1,
            height: 1,
          })
          .toPNG();
        await clipboard.write([
          new ClipboardItem({
            "image/png": new Blob([new Uint8Array(image)], {
              type: "image/png",
            }),
          }),
        ]);
      },
    );
    const pasted = await page.evaluate(() => window.electronApi.pasteImage());
    assert.ok(pasted.preview?.startsWith("data:image/png;base64,"));
    assert.equal(
      (await readFile(pasted.path)).subarray(1, 4).toString(),
      "PNG",
    );

    assert.deepEqual(
      (await page.evaluate(() => window.electronApi.getRuntime()))
        .namedWorkflows,
      ["fixture"],
    );
    await page.evaluate(() =>
      window.electronApi.controlAgent({
        type: "workflow_run",
        input: { name: "fixture", args: { from: "desktop" } },
      }),
    );
    await expect
      .poll(() =>
        page.evaluate(
          async () =>
            (await window.electronApi.getRuntime()).workflows.find(
              (run) => run.workflowName === "fixture",
            )?.returnValue,
        ),
      )
      .toEqual({ from: "desktop" });
    await page.reload();
    await expect(
      page.getByRole("log", { name: "Conversation messages" }),
    ).toBeVisible();
    await expect(monitor.getByRole("status")).toHaveText("Ready");
    await page.evaluate(() => {
      window.electronApi.controlWindow("minimize");
    });
    const stopped = page
      .evaluate(() => window.electronApi.send("Stop from monitor"))
      .catch(() => undefined);
    await monitor
      .getByRole("button", { name: "Stop" })
      .click({ timeout: 5000 });
    await expect(monitor.getByRole("status")).toHaveText("Ready");
    await stopped;
    await monitor.getByLabel("Show workspace").click();
    await monitor.getByLabel("Close monitor").click();
    await expect.poll(() => monitor.isClosed()).toBe(true);
    assert.equal(page.isClosed(), false);
    await page.screenshot({
      path: "test-results/electron-native-agent.png",
      animations: "disabled",
    });
    const reopened = desktop.waitForEvent("window");
    await page.keyboard.press("ControlOrMeta+u");
    const secondMonitor = await reopened;
    await expect(secondMonitor.getByRole("status")).toHaveText("Ready");
    await page.evaluate(() => window.electronApi.setTheme("dark"));
    await expect(secondMonitor.locator("html")).toHaveClass(/mocha/);
    await page.evaluate(() => {
      window.electronApi.controlWindow("close");
    });
    await expect.poll(() => secondMonitor.isClosed()).toBe(true);
    await desktop.close();
    desktop = undefined;
    desktop = await _electron.launch({
      env,
      args: [...(process.getuid?.() === 0 ? ["--no-sandbox"] : []), launcher],
      timeout: 30000,
    });
    const pending = await desktop.firstWindow();
    await expect(
      pending.getByRole("dialog", { name: "Agent approval", exact: true }),
    ).toBeVisible({ timeout: 20000 });
    const child = desktop.process();
    await desktop.close();
    assert.equal(
      child.exitCode,
      0,
      "Closing during a trust request must cancel initialization and exit",
    );
    desktop = undefined;
    console.log(
      "Native Electron agent passed: trust, Code Mode, file history, settings, shell, session transfer, queue recall, clipboard image, and workflow launch.",
    );
  } finally {
    releaseThirdResponse(undefined);
    await desktop?.close();
    await new Promise<void>((done) =>
      server.close(() => {
        done();
      }),
    );
    await rm(fixture, { recursive: true, force: true });
  }
}
void run().catch((error: unknown) => {
  console.error(error);
  process.exitCode = 1;
});
