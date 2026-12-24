import { createHash } from "node:crypto";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import type { RemoteServer as Server } from "../../../packages/yukino/src/remote/server.ts";

type Outbound = Parameters<Server["broadcast"]>[0];
const reference = resolve(import.meta.dirname, "../../../packages/yukino");
const originalCwd = process.cwd();
const directory = mkdtempSync(join(tmpdir(), "yukino-host-failures-"));
const scenarios: { name: string; messages: Outbound[] }[] = [];
try {
  process.chdir(directory);
  process.env.HOME = process.env.USERPROFILE = directory;
  const [
    { RemoteServer },
    { ConversationManager },
    { createDefaultRegistry },
    { asErrorString },
  ] = await Promise.all([
    import("../../../packages/yukino/src/remote/server.ts"),
    import("../../../packages/yukino/src/conversation/index.ts"),
    import("../../../packages/yukino/src/commands/commands.ts"),
    import("../../../packages/yukino/src/utils/index.ts"),
  ]);
  for (const name of [
    "provider-unknown",
    "provider-failed",
    "provider-save-failed",
    "model-failed",
    "model-unchanged",
    "image-empty",
    "image-invalid",
    "image-truncated",
    "image-replay",
    "resume-missing",
    "resume-invalid-index",
    "compact-failed",
  ]) {
    const messages: Outbound[] = [];
    const provider = {
      name: "p",
      protocol: "openai" as const,
      base_url: "https://example.invalid",
      api_key: "test",
      model: "m",
    };
    const bad = { ...provider, name: "bad" };
    Object.assign(bad, { protocol: "invalid" });
    const s = new RemoteServer({
      providers: [provider, bad],
      addr: "0",
      enableCoordinatorMode: false,
    });
    const handle = {
      client: {
        protocol: "openai",
        stream() {
          throw new Error("fixture compact failure");
        },
      },
      provider,
      cwd: directory,
      sessionId: "fixture-session",
      conv: new ConversationManager(),
      registry: { listVisibleToolNames: () => [], getAllSchemas: () => [] },
      cmdRegistry: createDefaultRegistry(),
      stopMemoryTasks: () => Promise.resolve(),
    };
    Object.assign(s, { agentHandle: handle });
    s["broadcast"] = (message) => messages.push(structuredClone(message));
    switch (name) {
      case "provider-unknown":
        await s["applyProviderSwitch"](99);
        break;
      case "provider-failed":
        await s["applyProviderSwitch"](1);
        break;
      case "provider-save-failed":
        await s["handleProviderSave"]({ ...provider, name: "" });
        break;
      case "model-failed":
        Object.assign(provider, { protocol: "invalid" });
        await s["applyModel"]("next");
        break;
      case "model-unchanged":
        await s["applyModel"]("m");
        break;
      case "image-empty":
        await s["handleImageUpload"](
          { clientId: "image", name: "empty.png", dataBase64: "" },
          (message) => messages.push(message),
        );
        break;
      case "image-truncated":
        await s["handleImageUpload"](
          {
            clientId: "image",
            name: "truncated.png",
            dataBase64: "iVBORw0KGgoAAQ==",
          },
          (message) => messages.push(message),
        );
        break;
      case "image-replay":
        for (let attempt = 0; attempt < 2; attempt++) {
          await s["handleImageUpload"](
            {
              clientId: "image",
              name: "sample image.png",
              dataBase64:
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
            },
            (message) => {
              if (message.type !== "image_saved") {
                throw new Error("Image upload failed");
              }
              messages.push({
                type: message.type,
                data: { ...message.data, path: basename(message.data.path) },
              });
            },
          );
        }
        break;
      case "image-invalid":
        await s["handleImageUpload"](
          {
            clientId: "image",
            name: "invalid.png",
            dataBase64: "bm90IGFuIGltYWdl",
          },
          (message) => messages.push(message),
        );
        break;
      case "resume-missing":
      case "resume-invalid-index":
        try {
          await s["handleResume"](name === "resume-missing" ? "missing" : "1x");
        } catch (error) {
          s["broadcast"]({
            type: "error",
            data: { message: asErrorString(error) },
          });
        }
        break;
      case "compact-failed":
        for (let i = 0; i < 30; i++) {
          handle.conv.appendMessages([
            { role: i % 2 ? "assistant" : "user", content: `message ${i}` },
          ]);
        }
        await s["handleCompact"]("fixture instructions");
        break;
    }
    for (const message of messages) {
      if (
        !("data" in message) ||
        !message.data ||
        typeof message.data !== "object" ||
        !("message" in message.data) ||
        typeof message.data.message !== "string"
      ) {
        continue;
      }
      message.data.message = message.data.message.replace(
        /^(Failed to (?:switch provider|switch model|save provider)): [\s\S]*$/u,
        "$1: <runtime-error>",
      );
    }
    scenarios.push({ name, messages });
  }
} finally {
  process.chdir(originalCwd);
  rmSync(directory, { recursive: true, force: true });
}
const sourceHash = createHash("sha256")
  .update(readFileSync(join(reference, "src/remote/server.ts")))
  .digest("hex");
const output = join(
  dirname(fileURLToPath(import.meta.url)),
  "../remote/testdata/host-failures.json",
);
const expected =
  JSON.stringify({ source_sha256: sourceHash, scenarios }, null, 2) + "\n";
if (process.argv.includes("--check")) {
  if (readFileSync(output, "utf8") !== expected) {
    throw new Error(
      "Remote host fixtures changed. Run make -C apps/yukino generate-host-failures",
    );
  }
} else {
  writeFileSync(output, expected);
}
console.log(JSON.stringify({ output, scenarios: scenarios.length }));
