import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, mkdir, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import WebSocket from "ws";
import { z } from "zod";

import { devtools } from "./devtools.ts";

const root = await mkdtemp(join(tmpdir(), "yukino-browser-smoke-"));
const home = join(root, "home");
const project = join(root, "project");
await mkdir(join(home, ".yukino"), { recursive: true });
await mkdir(join(project, ".yukino"), { recursive: true });
await writeFile(join(project, ".yukino", "config.yaml"), "theme: dark\n");
const checkScrolling = process.argv.includes("--scroll");
const checkInteractions = process.argv.includes("--interactions");
let requests = 0;
let answerInContext;
const provider = createServer((req, res) => {
  let body = "";
  req.on("data", (chunk: Buffer) => {
    body += chunk.toString();
  });
  req.on("end", () => {
    const request = z
      .object({
        messages: z.array(
          z.object({ role: z.string(), content: z.unknown().optional() }),
        ),
      })
      .parse(JSON.parse(body));
    requests++;
    const askQuestion = checkInteractions && requests === 2;
    if (checkInteractions && requests === 3) {
      answerInContext = request.messages.findLast(
        (message) => message.role === "tool",
      )?.content;
    }
    res.writeHead(200, { "content-type": "text/event-stream" });
    const chunk = {
      id: `local-${requests}`,
      object: "chat.completion.chunk",
      created: 1,
      model: "local",
      choices: [
        {
          index: 0,
          delta: {
            role: "assistant",
            ...(askQuestion
              ? {
                  tool_calls: [
                    {
                      index: 0,
                      id: "fixture-question",
                      type: "function",
                      function: {
                        name: "AskUserQuestion",
                        arguments: JSON.stringify({
                          questions: [
                            {
                              question: "Which options work for you?",
                              options: [{ label: "Alpha" }, { label: "Beta" }],
                              multiSelect: true,
                            },
                          ],
                        }),
                      },
                    },
                  ],
                }
              : {
                  content:
                    checkScrolling && requests === 1
                      ? "<system-reminder>PRIVATE_FIXTURE</system-reminder>LOCAL_BROWSER_OK\n\n" +
                        Array.from(
                          { length: 150 },
                          (_, i) => `Long response line ${String(i)}.`,
                        ).join("\n\n")
                      : "<system-reminder>PRIVATE_FIXTURE</system-reminder>LOCAL_BROWSER_OK",
                }),
          },
          finish_reason: null,
        },
      ],
    };
    res.write(`data: ${JSON.stringify(chunk)}\n\n`);
    res.write(
      `data: ${JSON.stringify({ ...chunk, choices: [{ index: 0, delta: {}, finish_reason: askQuestion ? "tool_calls" : "stop" }], usage: { prompt_tokens: 12, completion_tokens: 4, total_tokens: 16 } })}\n\n`,
    );
    res.end("data: [DONE]\n\n");
  });
});
provider.listen(0, "127.0.0.1");
await once(provider, "listening");
const address = provider.address();
assert.ok(address && typeof address === "object");
await writeFile(
  join(home, ".yukino", "config.yaml"),
  JSON.stringify({
    providers: [
      {
        name: "local",
        protocol: "openai-compat",
        base_url: `http://127.0.0.1:${address.port}/v1`,
        model: "local",
        api_key: "local-fixture",
        thinking: "off",
      },
    ],
    enable_memory: false,
    permission_mode: "default",
  }),
);
const entry = fileURLToPath(
  new URL(
    process.argv.includes("--source")
      ? "../../src/cli.ts"
      : "../../dist/main.js",
    import.meta.url,
  ),
);
const app = spawn(
  process.env.YUKINO_GO_BINARY || process.execPath,
  [
    ...(process.env.YUKINO_GO_BINARY
      ? []
      : ["--import", import.meta.resolve("tsx"), entry]),
    "--remote",
    "127.0.0.1:0",
  ],
  {
    cwd: project,
    env: {
      ...process.env,
      TSX_TSCONFIG_PATH: fileURLToPath(
        new URL("../../tsconfig.json", import.meta.url),
      ),
      HOME: home,
      OTEL_SDK_DISABLED: "true",
      SENTRY_DSN: "",
      LANGFUSE_PUBLIC_KEY: "",
      LANGFUSE_SECRET_KEY: "",
    },
    stdio: ["ignore", "pipe", "pipe"],
  },
);
let appLog = "";
const url = await new Promise((resolve, reject) => {
  const timer = setTimeout(() => {
    app.kill("SIGTERM");
    reject(new Error(`Remote startup timed out: ${appLog}`));
  }, 30_000);
  const read = (chunk: Buffer) => {
    appLog += chunk.toString();
    const match = /Remote server listening at (http:\/\/[^\s]+)/.exec(appLog);
    if (match) {
      clearTimeout(timer);
      resolve(match[1]);
    }
  };
  app.stdout.on("data", read);
  app.stderr.on("data", read);
  app.once("exit", (code) => {
    clearTimeout(timer);
    reject(new Error(`Remote exited ${code}: ${appLog}`));
  });
});
const chrome = spawn(
  process.env.CHROME_PATH ||
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  [
    "--headless=new",
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-background-networking",
    "--disable-extensions",
    "--disable-sync",
    "--remote-debugging-port=0",
    `--user-data-dir=${join(root, "chrome")}`,
    "about:blank",
  ],
  { stdio: ["ignore", "ignore", "pipe"] },
);
let socket: WebSocket | undefined;
const errors: string[] = [];
let failureEvidence: () => Promise<unknown> = () => Promise.resolve({});
let stage = "launching Chrome";
const deadline = setTimeout(() => {
  app.kill("SIGTERM");
  chrome.kill("SIGTERM");
}, 60_000);
try {
  const debuggerUrl = await new Promise<string>((resolve, reject) => {
    let log = "";
    chrome.stderr.on("data", (chunk: Buffer) => {
      log += chunk.toString();
      const match = /DevTools listening on (ws:\/\/[^\s]+)/.exec(log);
      if (match) {
        resolve(match[1]);
      }
    });
    chrome.once("exit", (code) => {
      reject(new Error(`Chrome exited ${code}: ${log}`));
    });
  });
  socket = new WebSocket(debuggerUrl);
  await once(socket, "open");
  const command = devtools(socket, ({ method, params }) => {
    if (method === "Runtime.exceptionThrown") {
      const { exceptionDetails } = z
        .object({
          exceptionDetails: z.object({
            text: z.string(),
            exception: z
              .object({ description: z.string().optional() })
              .optional(),
          }),
        })
        .parse(params);
      errors.push(
        exceptionDetails.exception?.description ?? exceptionDetails.text,
      );
    }
  });
  const { targetId } = await command("Target.createTarget", {
    url: "about:blank",
  });
  const attachment = await command("Target.attachToTarget", {
    targetId,
    flatten: true,
  });
  const sessionId = z.string().parse(attachment.sessionId);
  const page = (method: string, params = {}) =>
    command(method, params, sessionId);
  await page("Runtime.enable");
  await page("Page.enable");
  await page("Emulation.setDeviceMetricsOverride", {
    width: 390,
    height: 720,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await page("Page.navigate", { url });
  const evaluate = async (expression: string) => {
    const result = await page("Runtime.evaluate", {
      expression,
      awaitPromise: true,
      returnByValue: true,
    });
    if (result.exceptionDetails) {
      throw new Error(JSON.stringify(result.exceptionDetails));
    }
    return z.object({ value: z.unknown().optional() }).parse(result.result)
      .value;
  };
  failureEvidence = async () => {
    const { data } = await page("Page.captureScreenshot", { format: "png" });
    await writeFile(
      join(root, "failure.png"),
      Buffer.from(z.string().parse(data), "base64"),
    );
    return {
      body: await evaluate("document.documentElement.outerHTML"),
      errors,
      root,
    };
  };
  const waitFor = (condition: string) =>
    evaluate(
      `new Promise((resolve, reject) => { const test = () => { if (${condition}) { observer.disconnect(); clearTimeout(timer); resolve(true); } }; const observer = new MutationObserver(test); const timer = setTimeout(() => { observer.disconnect(); reject(new Error(document.body.innerText)); }, 15000); observer.observe(document.documentElement, { childList:true, subtree:true, attributes:true, characterData:true }); test(); })`,
    );
  await waitFor('document.querySelector("textarea")');
  stage = "reviewing project trust";
  const trustPanel = 'document.querySelector("[role=dialog] .request-panel")';
  await waitFor(
    `${trustPanel}?.querySelector("h2").innerText === "Trust project resources?" && !${trustPanel}.querySelector("button").disabled`,
  );
  assert.deepEqual(
    await evaluate(
      `Array.from(${trustPanel}.querySelectorAll("button"), button => button.querySelector("span span").textContent)`,
    ),
    ["once", "persistent", "deny"],
  );
  assert.equal(
    await evaluate(
      `${trustPanel}.querySelector("input, textarea, form") === null`,
    ),
    true,
  );
  assert.equal(await evaluate("document.body.scrollWidth <= innerWidth"), true);
  await evaluate(`${trustPanel}.querySelectorAll("button")[1].focus()`);
  await page("Input.dispatchKeyEvent", {
    type: "keyDown",
    key: "Tab",
    code: "Tab",
    modifiers: 8,
    windowsVirtualKeyCode: 9,
  });
  await page("Input.dispatchKeyEvent", {
    type: "keyUp",
    key: "Tab",
    code: "Tab",
    modifiers: 8,
    windowsVirtualKeyCode: 9,
  });
  assert.equal(
    await evaluate(
      `document.activeElement === ${trustPanel}.querySelector("button")`,
    ),
    true,
  );
  const { data: trustImage } = await page("Page.captureScreenshot", {
    format: "png",
  });
  await writeFile(
    join(root, "trust-mobile.png"),
    Buffer.from(z.string().parse(trustImage), "base64"),
  );
  await evaluate(`${trustPanel}.querySelectorAll("button")[2].click()`);
  await waitFor(
    '!document.querySelector(".request-panel") && !document.body.innerText.includes("Selected deny") && !document.body.innerText.includes("Trust project resources?")',
  );
  await page("Emulation.setDeviceMetricsOverride", {
    width: 1200,
    height: 850,
    deviceScaleFactor: 1,
    mobile: false,
  });
  const submit = (text: string) =>
    evaluate(
      `(() => { const input = document.querySelector('textarea[aria-label="Message input"]'); const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set; setter.call(input, ${JSON.stringify(text)}); input.dispatchEvent(new Event("input", {bubbles:true})); input.dispatchEvent(new KeyboardEvent("keydown", {key:"Enter", code:"Enter", bubbles:true})); return true; })()`,
    );
  await waitFor('document.body.innerText.includes("Connected")');
  await waitFor(
    'document.querySelector(".composer button") && document.body.innerText.includes("local")',
  );
  const composerStyle = z.record(z.string(), z.unknown()).parse(
    await evaluate(`(() => {
    const input = document.querySelector("textarea");
    input.focus();
    const field = getComputedStyle(input.closest(".composer-field"));
    const control = getComputedStyle(input);
    return { outline: field.outlineStyle, border: field.borderTopWidth,
      controlBorder: control.borderTopWidth, controlShadow: control.boxShadow };
  })()`),
  );
  assert.equal(composerStyle.outline, "none");
  assert.equal(composerStyle.border, "1px");
  assert.equal(composerStyle.controlBorder, "0px");
  const { data: composerImage } = await page("Page.captureScreenshot", {
    format: "png",
  });
  await writeFile(
    join(root, "composer.png"),
    Buffer.from(z.string().parse(composerImage), "base64"),
  );
  stage = "previewing an image attachment";
  await evaluate(`(() => {
    const input = document.querySelector('input[type="file"]');
    const files = new DataTransfer();
    const bytes = Uint8Array.from(atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="), c => c.charCodeAt(0));
    files.items.add(new File([bytes], "sample.png", {type:"image/png"}));
    input.files = files.files;
    input.dispatchEvent(new Event("change", { bubbles:true }));
  })()`);
  await waitFor(
    `document.querySelector('.composer img[alt="sample.png"]') && !document.querySelector('[aria-label="Send message"]').disabled`,
  );
  assert.equal(await evaluate('document.querySelector("textarea").value'), "");
  await evaluate(
    `document.querySelector('[aria-label="Remove sample.png"]').click()`,
  );
  await waitFor(
    `!document.querySelector(".composer img") && document.querySelector('[aria-label="Send message"]').disabled`,
  );
  stage = "checking transcript and scroll behavior";
  await submit("Verify this local browser session");
  await waitFor('document.body.innerText.includes("LOCAL_BROWSER_OK")');
  assert.equal(
    await evaluate('document.body.innerText.includes("PRIVATE_FIXTURE")'),
    false,
  );
  await waitFor(
    'document.querySelector("footer [data-slot=collapsible-trigger]")?.innerText.includes("Cache warming: off")',
  );
  await evaluate(
    'document.querySelector("footer [data-slot=collapsible-trigger]").click()',
  );
  await waitFor(
    'document.querySelector("footer pre")?.innerText.includes("Context (last actual request):")',
  );
  await submit("/warming stop");
  await waitFor('document.body.innerText.includes("user_stopped")');
  await submit("/name browser-smoke");
  await waitFor('document.body.innerText.includes("browser-smoke")');
  if (checkScrolling) {
    const scrollChecks = z.record(z.string(), z.unknown()).parse(
      await evaluate(`(async () => {
    const viewport = document.querySelector('[role="log"]');
    const settle = () => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    for(let i=0;i<30;i++) await settle();
    if (viewport.scrollHeight <= viewport.clientHeight) throw new Error('Expected overflowing transcript');
    const initialGap = viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop;
    const initialBottom = viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop < 8;
    viewport.dispatchEvent(new WheelEvent('wheel', {deltaY:-500, bubbles:true}));
    viewport.scrollTop = 0;
    viewport.dispatchEvent(new Event('scroll'));
    await settle();
    const button = document.querySelector('[aria-label="Scroll to the latest message"]');
    if (!button) throw new Error('Missing return-to-bottom button after scrolling up');
    document.querySelector('footer [data-slot=collapsible-trigger]').click();
    await settle();
    if (viewport.scrollTop !== 0) throw new Error('Viewport resize interrupted reading older messages');
    button.click();
    for (let i=0;i<180;i++) {
      await settle();
      if (viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop < 8) return {initialBottom, initialGap, resumed:true};
    }
    throw new Error('Did not resume following the transcript');
  })()`),
    );
    assert.equal(scrollChecks.initialBottom, true);
    assert.equal(scrollChecks.resumed, true);
  }
  if (checkInteractions) {
    stage = "answering a multiple-choice question";
    await submit("Verify interactive questions");
    await waitFor(
      'document.querySelector(".request-panel h2")?.innerText === "Which options work for you?"',
    );
    assert.equal(
      await evaluate(
        'document.querySelector(".request-panel button[type=submit]").disabled',
      ),
      true,
    );
    await evaluate(`(() => {
      const options = document.querySelectorAll('.request-panel [role="checkbox"]');
      options[0].click();
      options[2].click();
    })()`);
    await waitFor(
      "document.querySelector('.request-panel [aria-label=\"Custom answer\"]')",
    );
    await evaluate(`(() => {
      const input = document.querySelector('.request-panel [aria-label="Custom answer"]');
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set;
      setter.call(input, "  custom  ");
      input.dispatchEvent(new Event("input", { bubbles: true }));
    })()`);
    await evaluate(
      'document.querySelector(".request-panel button[type=submit]").click()',
    );
    await waitFor(
      '!document.querySelector(".request-panel") && !document.querySelector(\'button[aria-label="Stop the current turn"]\')',
    );
    assert.match(JSON.stringify(answerInContext), /Alpha, custom/);
    stage = "opening plan approval";
    await submit("/plan Check the approval dialog");
    await waitFor(
      'document.querySelector(\'[role="dialog"][aria-label="Plan approval"]\')',
    );
    stage = "dismissing plan approval";
    await page("Input.dispatchKeyEvent", {
      type: "keyDown",
      key: "Escape",
      code: "Escape",
      windowsVirtualKeyCode: 27,
    });
    await page("Input.dispatchKeyEvent", {
      type: "keyUp",
      key: "Escape",
      code: "Escape",
      windowsVirtualKeyCode: 27,
    });
    await waitFor(
      'document.body.innerText.includes("Planning mode is still active.") && !document.querySelector(\'[role="dialog"][aria-label="Plan approval"]\')',
    );
    assert.equal(
      await evaluate(
        "document.querySelector('[aria-label=\"Permission mode Plan\"]') !== null",
      ),
      true,
    );
  }
  stage = "opening the session tree";
  await submit("/tree");
  await waitFor(
    'document.querySelector(\'[role="dialog"][aria-label="Session tree"]\')',
  );
  const body = await evaluate("document.body.innerText");
  await writeFile(join(root, "body.txt"), z.string().parse(body));
  const { data } = await page("Page.captureScreenshot", { format: "png" });
  const screenshot = join(root, "remote-browser.png");
  await writeFile(screenshot, Buffer.from(z.string().parse(data), "base64"));
  assert.equal(requests, checkInteractions ? 4 : 1);
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ screenshot, root, requests, body }));
} catch (error) {
  console.error(
    JSON.stringify({ stage, root, error: String(error).slice(0, 500) }),
  );
  const evidence = await failureEvidence().catch(() => ({ errors, root }));
  await writeFile(join(root, "failure.json"), JSON.stringify(evidence));
  console.error(JSON.stringify(evidence));
  throw error;
} finally {
  clearTimeout(deadline);
  socket?.close();
  app.kill("SIGTERM");
  chrome.kill("SIGTERM");
  provider.close();
  await writeFile(join(root, "app.log"), appLog);
}
