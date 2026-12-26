import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  mkdtemp,
  mkdir,
  readFile,
  readdir,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { terminalCommand } from "@main/terminal-command.ts";
import { _electron, expect, type ElectronApplication } from "@playwright/test";

async function run(): Promise<void> {
  const fixture = await realpath(
    await mkdtemp(join(tmpdir(), "yukino-desktop-smoke-")),
  );
  const project = join(fixture, "project");
  const loose = join(fixture, "files");
  const userData = join(fixture, "profile");
  await mkdir(project);
  execFileSync("git", ["init", "--quiet"], { cwd: project });
  await mkdir(loose);
  await writeFile(join(loose, "notes.txt"), "Local notes\n");
  await writeFile(join(loose, "other.txt"), "Other notes\n");
  await mkdir(userData);
  await mkdir(join(fixture, ".yukino"));
  await writeFile(join(fixture, ".yukino", "config.yaml"), "theme: dark\n");
  await writeFile(join(project, "hello.ts"), "export const value = 1;\n");
  await writeFile(
    join(userData, "state.json"),
    JSON.stringify({ cwd: project }),
  );
  const launcher = join(fixture, "main.cjs");
  await writeFile(
    launcher,
    `const {app}=require("electron"); app.setPath("userData", ${JSON.stringify(userData)}); require(${JSON.stringify(resolve(".vite/main/index.cjs"))});`,
  );
  let desktop: ElectronApplication | undefined;
  let completed = false;
  try {
    desktop = await _electron.launch({
      env: {
        ...process.env,
        HOME: fixture,
        USERPROFILE: fixture,
        SHELL: "/bin/sh",
        YUKINO_LOG_LEVEL: "debug",
      },
      args: [...(process.getuid?.() === 0 ? ["--no-sandbox"] : []), launcher],
      timeout: 30_000,
    });
    const page = await desktop.firstWindow();
    await page.waitForFunction(() => Boolean(window.electronApi), {
      timeout: 15_000,
    });
    const maximize = page.getByRole("button", {
      name: "Maximize window",
      exact: true,
    });
    const restore = page.getByRole("button", {
      name: "Restore window",
      exact: true,
    });
    if (process.platform === "darwin") {
      await desktop.evaluate(({ BrowserWindow, screen }) => {
        const window = BrowserWindow.getAllWindows()[0];
        window.setBounds(
          screen.getDisplayMatching(window.getBounds()).workArea,
        );
      });
      await restore.click();
      await expect(maximize).toBeVisible();
    }
    await desktop.evaluate(({ BrowserWindow }) => {
      BrowserWindow.getAllWindows()[0].setSize(900, 600);
    });
    await maximize.click();
    await expect(restore).toBeVisible();
    await restore.press("Enter");
    await expect(maximize).toBeVisible();
    await page
      .getByRole("button", { name: "Minimize window", exact: true })
      .click();
    await expect
      .poll(() =>
        desktop?.evaluate(({ BrowserWindow }) =>
          BrowserWindow.getAllWindows()[0].isMinimized(),
        ),
      )
      .toBe(true);
    const executable = desktop.process().spawnfile;
    execFileSync(
      executable,
      [...(process.getuid?.() === 0 ? ["--no-sandbox"] : []), launcher],
      {
        env: { ...process.env, HOME: fixture, USERPROFILE: fixture },
        timeout: 10000,
      },
    );
    await expect
      .poll(() =>
        desktop?.evaluate(({ BrowserWindow }) =>
          BrowserWindow.getAllWindows().map((window) => window.isMinimized()),
        ),
      )
      .toEqual([false]);
    await page.waitForFunction(() =>
      document.documentElement.classList.contains("mocha"),
    );
    assert.equal(
      await desktop.evaluate(({ BrowserWindow }) =>
        BrowserWindow.getAllWindows()[0].getBackgroundColor().toLowerCase(),
      ),
      "#1e1e2e",
    );
    await page.evaluate(() => window.electronApi.setTheme("light"));
    await page.waitForFunction(() =>
      document.documentElement.classList.contains("latte"),
    );
    assert.equal(
      await desktop.evaluate(({ BrowserWindow }) =>
        BrowserWindow.getAllWindows()[0].getBackgroundColor().toLowerCase(),
      ),
      "#eff1f5",
    );
    const settings = await page.evaluate(() =>
      window.electronApi.getSettings(),
    );
    assert.deepEqual(settings.providers, []);
    assert.equal(settings.preferences.values.theme, "light");
    assert.match(
      await readFile(join(fixture, ".yukino", "config.yaml"), "utf8"),
      /theme: light/u,
    );
    const agent = await page.evaluate(() => window.electronApi.init());
    if (agent.ok) {
      await expect
        .poll(() =>
          desktop?.evaluate(
            ({ Menu }) =>
              Menu.getApplicationMenu()?.getMenuItemById("newSession")?.enabled,
          ),
        )
        .toBe(true);
    }
    const menu = await desktop.evaluate(({ BrowserWindow, Menu, shell }) => {
      const window = BrowserWindow.getAllWindows()[0];
      const menu = Menu.getApplicationMenu()!;
      const help = menu.items.find((item) => item.role === "help");
      const repository = help?.submenu?.getMenuItemById("github-repository");
      const commandCenter = menu.getMenuItemById("commandCenter");
      if (!repository || !commandCenter?.enabled) {
        throw new Error("Application menu actions are missing or disabled");
      }
      let externalUrl: string | undefined;
      const openExternal = shell.openExternal.bind(shell);
      shell.openExternal = async (url) => {
        externalUrl = url;
      };
      try {
        const args = [{}, window, window.webContents];
        Reflect.apply(repository.click, repository, args);
        Reflect.apply(commandCenter.click, commandCenter, args);
      } finally {
        shell.openExternal = openExternal;
      }
      return { externalUrl, accelerator: commandCenter.accelerator };
    });
    assert.equal(
      menu.externalUrl,
      "https://github.com/hangtiancheng/yukino-code",
    );
    assert.equal(menu.accelerator, "CommandOrControl+K");
    const zoomLevels = await desktop.evaluate(({ BrowserWindow, Menu }) => {
      const window = BrowserWindow.getAllWindows()[0];
      const view = Menu.getApplicationMenu()?.items.find(
        (item) => item.role?.toLowerCase() === "viewmenu",
      )?.submenu;
      return ["zoomin", "resetzoom", "zoomout", "resetzoom"].map((role) => {
        const item = view?.items.find(
          (item) => item.role?.toLowerCase() === role,
        );
        if (!item) {
          throw new Error(`Missing native View menu role: ${role}`);
        }
        Reflect.apply(item.click, item, [{}, window, window.webContents]);
        return window.webContents.getZoomLevel();
      });
    });
    assert(zoomLevels[0] > 0);
    assert.equal(zoomLevels[1], 0);
    assert(zoomLevels[2] < 0);
    assert.equal(zoomLevels[3], 0);
    const commands = page.getByRole("dialog", { name: "Command center" });
    await expect(commands).toBeVisible();
    await commands.getByRole("combobox").press("ControlOrMeta+k");
    await expect(commands).toBeHidden();
    await page.keyboard.press("ControlOrMeta+k");
    await expect(commands).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(commands).toBeHidden();
    const menuButton = page.getByRole("button", { name: "Application menu" });
    const initialScale = await page.evaluate(() => window.devicePixelRatio);
    for (const zoom of [1.25, 0.8]) {
      await desktop.evaluate(({ BrowserWindow }, factor) => {
        BrowserWindow.getAllWindows()[0].webContents.setZoomFactor(factor);
      }, zoom);
      await expect
        .poll(() => page.evaluate(() => window.devicePixelRatio))
        .toBeCloseTo(initialScale * zoom);
      const expectedAnchor = await menuButton.evaluate((button, factor) => {
        const { left, bottom } = button.getBoundingClientRect();
        return { x: Math.round(left * factor), y: Math.round(bottom * factor) };
      }, zoom);
      const popup = await desktop.evaluate(async ({ BrowserWindow, Menu }) => {
        const { webContents } = BrowserWindow.getAllWindows()[0];
        const menu = Menu.getApplicationMenu()!;
        const originalPopup = menu.popup.bind(menu);
        const { promise, resolve, reject } = Promise.withResolvers<{
          x: number | undefined;
          y: number | undefined;
        }>();
        const timer = setTimeout(() => {
          reject(new Error("Menu did not open"));
        }, 5000);
        menu.popup = ({ x, y } = {}) => {
          resolve({ x, y });
        };
        try {
          const [anchor] = await Promise.all([
            promise,
            webContents.executeJavaScript(
              "document.querySelector('button[aria-label=\"Application menu\"]').click()",
            ),
          ]);
          return anchor;
        } finally {
          clearTimeout(timer);
          menu.popup = originalPopup;
        }
      });
      assert.deepEqual(popup, expectedAnchor);
    }
    await desktop.evaluate(({ BrowserWindow }) => {
      BrowserWindow.getAllWindows()[0].webContents.setZoomFactor(1);
    });
    const initial = await page.evaluate(
      (cwd) => window.electronApi.workspaceRead(cwd, "hello.ts"),
      project,
    );
    assert.equal(initial.content, "export const value = 1;\n");
    const saved = await page.evaluate(
      ({ cwd, file }) =>
        window.electronApi.workspaceSave(
          cwd,
          file.path,
          "export const value = 2;\n",
          file.revision,
        ),
      { cwd: project, file: initial },
    );
    assert.equal(saved.content, "export const value = 2;\n");
    assert.equal(
      await readFile(join(project, "hello.ts"), "utf8"),
      saved.content,
    );
    const traversal = await page.evaluate(
      (cwd) =>
        window.electronApi.workspaceRead(cwd, "../profile/state.json").then(
          () => false,
          () => true,
        ),
      project,
    );
    assert.equal(traversal, true);
    await writeFile(join(project, "hello.ts"), "export const value = 3;\n");
    const stale = await page.evaluate(
      ({ cwd, file }) =>
        window.electronApi
          .workspaceSave(cwd, file.path, "stale draft", file.revision)
          .then(
            () => false,
            () => true,
          ),
      { cwd: project, file: saved },
    );
    assert.equal(stale, true);
    await page.evaluate(() => {
      console.warn("Smoke renderer warning token=smoke-credential");
    });
    await desktop.evaluate(({ app, shell }) => {
      shell.openPath = async (path) => {
        if (path !== app.getPath("logs")) {
          throw new Error("Open logs must use the application log directory");
        }
        return "";
      };
    });
    await page.evaluate(() => window.electronApi.openLogs());
    if (agent.ok) {
      await page
        .locator(".monaco-editor")
        .first()
        .waitFor({ state: "visible", timeout: 15_000 });
    }
    {
      const closeNavigation = page.getByRole("button", {
        name: "Close session navigation",
      });
      if (await closeNavigation.isVisible()) {
        await closeNavigation.click();
      }
      const code = page.getByRole("button", { name: "Code", exact: true });
      if ((await code.getAttribute("aria-pressed")) === "false") {
        await code.click();
      }
      const toggle = page.getByRole("button", {
        name: "Terminal",
        exact: true,
      });
      await toggle.click();
      const terminal = page.getByRole("region", {
        name: "Terminal",
        exact: true,
      });
      const input = terminal.locator(".xterm-helper-textarea");
      const output = terminal.locator(".xterm-rows");
      if (!terminalCommand({ cols: 80, rows: 24 }).stty) {
        const line = terminal.getByRole("textbox", { name: "Shell command" });
        await expect(line).toBeFocused();
        await line.fill(process.platform === "win32" ? "cd" : "pwd");
        await line.press("Enter");
        await expect(output).toContainText(/[\\/]project/u);
        await toggle.click();
        await expect(terminal).toHaveCount(0);
      } else {
        await expect(input).toBeFocused();
        await input.press("Control+b");
        await input.press("Control+u");
        await expect(
          page.getByRole("button", { name: "Show sessions" }),
        ).toBeVisible();
        const cursor = terminal.locator(".xterm-cursor-bar");
        await expect(cursor).toBeVisible();
        await toggle.focus();
        await expect(cursor).toBeVisible();
        await input.focus();
        await page.keyboard.type('test -t 0 && printf "pty_%s\\n" ready; pwd');
        await page.keyboard.press("Enter");
        await expect(output).toContainText("pty_ready");
        await expect(output).toContainText(/[/]project/u);
        await page.keyboard.type('printf "size_%s\\n" "$(stty size)"');
        await page.keyboard.press("Enter");
        await expect(output).toContainText(/size_[1-9]\d* [1-9]\d*/u);

        await page.keyboard.type('cd ..; printf "job_%s\\n" running; sleep 30');
        await page.keyboard.press("Enter");
        await expect(output).toContainText("job_running");
        await page.keyboard.press("Control+c");
        await page.keyboard.type('printf "cwd_%s\\n" "${PWD##*/}"');
        await page.keyboard.press("Enter");
        await expect(output).toContainText(`cwd_${fixture.split("/").at(-1)}`);

        await code.click();
        await expect(terminal).toBeHidden();
        await code.click();
        await expect(output).toContainText(`cwd_${fixture.split("/").at(-1)}`);
        await input.focus();
        await page.keyboard.type('printf "%s" "$$" > .terminal-shell-pid');
        await page.keyboard.press("Enter");
        const pidFile = join(fixture, ".terminal-shell-pid");
        const shellPid = async (): Promise<number> =>
          Number(await readFile(pidFile, "utf8").catch(() => ""));
        await expect.poll(shellPid).toBeGreaterThan(0);
        const pid = await shellPid();
        await toggle.click();
        await expect(terminal).toHaveCount(0);
        await expect
          .poll(() => {
            try {
              process.kill(pid, 0);
              return "running";
            } catch (error) {
              return (error as NodeJS.ErrnoException).code;
            }
          })
          .toBe("ESRCH");
      }
    }
    await page.screenshot({
      path: "test-results/electron-desktop.png",
      animations: "disabled",
    });
    await desktop.close();
    desktop = undefined;
    const logDirectory = join(userData, "logs");
    const logFiles = (await readdir(logDirectory)).filter((name) =>
      name.endsWith(".jsonl"),
    );
    assert.equal(logFiles.length, 1);
    const logs = await readFile(join(logDirectory, logFiles[0]), "utf8");
    assert.match(logs, /Application starting/);
    assert.match(logs, /Application stopped/);
    assert.match(logs, /IPC request failed/);
    assert.match(logs, /workspace:read/);
    assert.match(logs, /yukino:open-logs/);
    assert.match(logs, /Smoke renderer warning/);
    assert.match(logs, /\[Redacted\]/);
    assert.doesNotMatch(
      logs,
      /smoke-credential|stale draft|export const value/,
    );
    const missing = join(
      fixture,
      "TestExecutorContextMappingPersistence-deleted",
    );
    await writeFile(join(fixture, ".yukino", "config.yaml"), "theme: dark\n");
    await writeFile(
      join(userData, "state.json"),
      JSON.stringify({ cwd: missing }),
    );
    desktop = await _electron.launch({
      env: { ...process.env, HOME: fixture, USERPROFILE: fixture },
      args: [...(process.getuid?.() === 0 ? ["--no-sandbox"] : []), launcher],
      timeout: 30_000,
    });
    const recovery = await desktop.firstWindow();
    await recovery.waitForFunction(() => Boolean(window.electronApi));
    const failures = await recovery.evaluate(() =>
      Promise.all([window.electronApi.init(), window.electronApi.init()]),
    );
    for (const failure of failures) {
      assert.ok(!failure.ok);
      assert.equal(failure.kind, "project");
      assert.doesNotMatch(failure.error, /ENOENT|lstat/);
      assert.equal(failure.details, missing);
    }
    await recovery
      .getByRole("heading", { name: "Unable to open project" })
      .waitFor();
    await recovery.waitForFunction(() =>
      document.documentElement.classList.contains("mocha"),
    );
    await recovery.screenshot({
      path: "test-results/electron-project-recovery.png",
      animations: "disabled",
    });
    await desktop.evaluate(({ dialog }, path) => {
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [path],
      });
    }, project);
    const selected = await recovery.evaluate(() =>
      window.electronApi.selectFolder(),
    );
    assert.equal(selected.cwd, project);
    const recovered = await recovery.evaluate(
      (cwd) => window.electronApi.workspaceRead(cwd, "hello.ts"),
      selected.cwd,
    );
    assert.equal(recovered.content, "export const value = 3;\n");
    await desktop.evaluate(({ dialog }, path) => {
      dialog.showOpenDialog = async () => ({
        canceled: false,
        filePaths: [path],
      });
    }, loose);
    await recovery.evaluate(() => window.electronApi.selectFolder());
    const workspace = await recovery.evaluate(() =>
      window.electronApi.workspaceInfo(),
    );
    assert.equal(workspace.isGitRepo, false);
    await assert.rejects(
      recovery.evaluate(
        (cwd) => window.electronApi.workspaceRead(cwd, "hello.ts"),
        project,
      ),
      /working directory has changed/,
    );
    await assert.rejects(
      recovery.evaluate(() => window.electronApi.workspaceList()),
      /Git working tree/,
    );
    await assert.rejects(
      recovery.evaluate(() => window.electronApi.workspaceSnapshot()),
      /Git working tree/,
    );
    await desktop.evaluate(
      ({ dialog }, paths) => {
        dialog.showOpenDialog = async () => ({
          canceled: false,
          filePaths: paths,
        });
      },
      [join(loose, "notes.txt"), join(loose, "other.txt")],
    );
    const viewFiles = recovery.getByRole("button", {
      name: "View files",
      exact: true,
    });
    await viewFiles.click();
    const viewer = recovery.getByRole("region", { name: "Files", exact: true });
    await expect(recovery.getByRole("dialog")).toHaveCount(0);
    const openFiles = viewer.getByRole("button", {
      name: "Open files",
      exact: true,
    });
    await openFiles.click();
    const lines = viewer.locator(".view-lines");
    await expect(lines).toContainText("Local notes");
    const notes = viewer.getByRole("textbox", {
      name: "File editor: notes.txt",
    });
    const save = viewer.getByRole("button", { name: "Save", exact: true });
    await notes.press("End");
    await recovery.keyboard.insertText(" edited");
    await expect(save).toBeEnabled();
    await notes.press("ControlOrMeta+s");
    await expect
      .poll(() => readFile(join(loose, "notes.txt"), "utf8"))
      .toBe("Local notes edited\n");
    await notes.press("End");
    await recovery.keyboard.insertText(" draft");
    await expect(save).toBeEnabled();
    await writeFile(join(loose, "notes.txt"), "External notes\n");
    await notes.press("ControlOrMeta+s");
    await expect(viewer.getByRole("alert")).toContainText(
      "your draft was preserved",
    );
    await expect(lines).toContainText("draft");
    await expect(
      viewer.getByRole("button", { name: "Compare with disk" }),
    ).toHaveCount(0);
    await viewer.getByRole("button", { name: "Discard draft" }).click();
    await expect(lines).toContainText("External notes");
    await viewer.getByRole("tab", { name: "other.txt", exact: true }).click();
    await expect(lines).toContainText("Other notes");
    await recovery.screenshot({
      path: "test-results/electron-file-viewer.png",
      animations: "disabled",
    });

    const other = viewer.getByRole("textbox", {
      name: "File editor: other.txt",
    });
    await other.press("End");
    await recovery.keyboard.insertText(" draft");
    await expect(save).toBeEnabled();
    const editorMenuAvailability = () =>
      desktop?.evaluate(({ Menu }) => {
        const menu = Menu.getApplicationMenu();
        return ["saveFile", "commandCenter"].map(
          (id) => menu?.getMenuItemById(id)?.enabled,
        );
      });
    await expect.poll(editorMenuAvailability).toEqual([true, true]);
    await viewer
      .getByRole("button", { name: "Close other.txt" })
      .press("Enter");
    const closeFile = recovery.getByRole("dialog", {
      name: "Close unsaved file?",
    });
    await expect(closeFile).toBeVisible();
    await expect.poll(editorMenuAvailability).toEqual([false, false]);
    await recovery.keyboard.press("ControlOrMeta+s");
    await recovery.keyboard.press("ControlOrMeta+k");
    await expect(
      recovery.getByRole("dialog", { name: "Command center" }),
    ).toBeHidden();
    await closeFile.getByRole("button", { name: "Keep draft" }).click();
    await expect(closeFile).toBeHidden();
    await expect.poll(editorMenuAvailability).toEqual([true, true]);
    assert.equal(
      await readFile(join(loose, "other.txt"), "utf8"),
      "Other notes\n",
    );
    const unsaved = recovery.getByRole("dialog", { name: "Unsaved files" });
    const returnToSave = unsaved.getByRole("button", {
      name: "Return to Save",
    });
    await recovery.keyboard.press("ControlOrMeta+o");
    await expect(
      unsaved.getByRole("button", { name: "Switch anyway" }),
    ).toBeVisible();
    await recovery.keyboard.press("ControlOrMeta+k");
    await expect(
      recovery.getByRole("dialog", { name: "Command center" }),
    ).toBeHidden();
    await unsaved.getByRole("button", { name: "Keep editing" }).click();
    await expect(unsaved).toBeHidden();
    await expect(lines).toContainText("Other notes draft");

    await recovery
      .getByRole("button", { name: "Close window", exact: true })
      .click();
    await expect(
      unsaved.getByRole("button", { name: "Discard and Close" }),
    ).toBeVisible();
    await expect(returnToSave).toBeFocused();
    await returnToSave.click();
    await expect(unsaved).toBeHidden();
    await expect(lines).toContainText("Other notes draft");

    await desktop.evaluate(({ BrowserWindow }) => {
      BrowserWindow.getAllWindows()[0].reload();
    });
    const discardAndReload = unsaved.getByRole("button", {
      name: "Discard and Reload",
    });
    await expect(discardAndReload).toBeVisible();
    await recovery.keyboard.press("Escape");
    await expect(unsaved).toBeHidden();
    await expect(lines).toContainText("Other notes draft");

    await desktop.evaluate(({ BrowserWindow }) => {
      BrowserWindow.getAllWindows()[0].reload();
    });
    await expect(discardAndReload).toBeVisible();
    await Promise.all([
      recovery.waitForEvent("domcontentloaded", { timeout: 10_000 }),
      discardAndReload.click(),
    ]);
    await viewFiles.click();
    await openFiles.click();
    await viewer.getByRole("tab", { name: "other.txt", exact: true }).click();
    await expect(lines).toContainText("Other notes");
    await expect(lines).not.toContainText("draft");
    await other.press("End");
    await recovery.keyboard.insertText(" draft");
    await expect(save).toBeEnabled();

    await desktop.evaluate(({ app }) => {
      app.quit();
    });
    const discardAndQuit = unsaved.getByRole("button", {
      name: "Discard and Quit",
    });
    await expect(discardAndQuit).toBeVisible();
    await returnToSave.click();
    await expect(unsaved).toBeHidden();
    await expect(lines).toContainText("Other notes draft");

    await desktop.evaluate(({ app }) => {
      app.quit();
    });
    await expect(discardAndQuit).toBeVisible();
    await Promise.all([
      recovery.waitForEvent("close", { timeout: 10_000 }),
      discardAndQuit.click(),
    ]);
    assert.equal(
      await readFile(join(loose, "other.txt"), "utf8"),
      "Other notes\n",
    );
    completed = true;
  } finally {
    try {
      if (desktop) {
        const child = desktop.process();
        const timer = setTimeout(() => {
          child.kill("SIGKILL");
        }, 10_000);
        try {
          await desktop.close();
          if (completed) {
            assert.equal(
              child.exitCode,
              0,
              "Electron must exit gracefully after cleanup",
            );
          }
        } finally {
          clearTimeout(timer);
        }
      }
    } finally {
      await rm(fixture, { recursive: true, force: true });
    }
  }
  console.log(
    "Electron smoke passed: preload IPC, integrated terminal, file reads/writes, traversal rejection, save conflict, unsaved drafts, missing-project recovery, Pino logs, credential redaction and graceful shutdown.",
  );
}

void run().catch((error: unknown) => {
  console.error(error);
  process.exitCode = 1;
});
