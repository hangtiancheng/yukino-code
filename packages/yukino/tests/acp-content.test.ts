import { join } from "node:path";

import { RequestError } from "@agentclientprotocol/sdk";
import { expect, it } from "vitest";

import { textBlock, toAcpContent, toPromptInput } from "@/acp/content.js";
import { sessionMcpServers } from "@/acp/mcp.js";
import { describeTool, toolResult } from "@/acp/updates.js";

it("keeps ACP text and embedded resources in order across an attachment", () => {
  const uri = "file:///report";
  const image = { type: "image" as const, mimeType: "image/png", data: "AQ==" };
  const input = toPromptInput([
    textBlock("read"),
    { type: "resource_link", uri, name: "report", description: "notes" },
    { type: "resource", resource: { uri, text: "data" } },
    image,
    textBlock("after"),
    {
      type: "resource",
      resource: { uri, mimeType: image.mimeType, blob: image.data },
    },
  ]);
  expect(input.text).toBe(
    "read\nreport (file:///report)\nnotes\nfile:///report\ndata",
  );
  expect([...toAcpContent(input.attachments ?? [])]).toEqual([
    image,
    textBlock("after"),
    image,
  ]);
  expect(toPromptInput([textBlock("plain")])).toEqual({ text: "plain" });
  expect(toPromptInput([image]).text).toBe("");
});

it("rejects empty and unsupported prompt blocks", () => {
  expect(() => toPromptInput([textBlock(" ")])).toThrow(RequestError);
  expect(() =>
    toPromptInput([{ type: "image", mimeType: "text/plain", data: "" }]),
  ).toThrow(RequestError);
  expect(() =>
    toPromptInput([
      { type: "resource", resource: { uri: "file:///f", blob: "" } },
    ]),
  ).toThrow(RequestError);
  expect(() =>
    toPromptInput([{ type: "audio", mimeType: "audio/wav", data: "" }]),
  ).toThrow(RequestError);
});

it("preserves structured tool results and falls back to plain output", () => {
  expect(
    describeTool("a", "ReadFile", { file_path: "file.ts" }, process.cwd()),
  ).toMatchObject({
    kind: "read",
    locations: [{ path: join(process.cwd(), "file.ts") }],
  });
  expect(describeTool("b", "Other", {}, process.cwd())).toMatchObject({
    kind: "other",
  });
  expect(
    toolResult("a", "plain", false, [
      null,
      {
        type: "document",
        source: { type: "base64", media_type: "application/pdf", data: "AQ==" },
      },
    ]),
  ).toMatchObject({
    status: "completed",
    content: [
      {
        type: "content",
        content: {
          type: "resource",
          resource: { mimeType: "application/pdf", blob: "AQ==" },
        },
      },
    ],
  });
  expect(
    toolResult("b", "failed", true, [null, {}, textBlock("")]),
  ).toMatchObject({
    status: "failed",
    content: [{ type: "content", content: textBlock("failed") }],
  });
});

it("keeps session MCP launch settings literal and rejects invalid transports", () => {
  const cwd = process.cwd();
  const stdio = {
    name: "local",
    command: process.execPath,
    args: ["-v"],
    env: [{ name: "A", value: "$HOME" }],
  };
  const http = {
    type: "http" as const,
    name: "server",
    url: "https://example.com/mcp",
    headers: [{ name: "X-Example", value: "v" }],
  };
  expect(sessionMcpServers([stdio, http], cwd)).toMatchObject([
    {
      transport: "stdio",
      cwd,
      env: { A: "$HOME" },
      inherit_env: false,
      expand_env: false,
    },
    {
      transport: "http",
      headers: { "X-Example": "v" },
      inherit_env: false,
      expand_env: false,
    },
  ]);
  expect(() => sessionMcpServers([stdio, stdio], cwd)).toThrow(RequestError);
  expect(() => sessionMcpServers([{ ...stdio, command: "node" }], cwd)).toThrow(
    RequestError,
  );
  expect(() => sessionMcpServers([{ ...http, type: "sse" }], cwd)).toThrow(
    RequestError,
  );
  expect(() =>
    sessionMcpServers([{ ...http, url: "file:///example" }], cwd),
  ).toThrow(RequestError);
});
