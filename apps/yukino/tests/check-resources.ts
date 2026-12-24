import {
  buildPlanPrompt,
  buildReviewPrompt,
} from "../../../packages/yukino/src/commands/prompts.ts";
import { McpAppRequestSchema } from "../../../packages/yukino/src/mcp/apps.ts";
import { MCPServerConfigSchema } from "../../../packages/yukino/src/mcp/config.ts";
import { decideMode } from "../../../packages/yukino/src/mcp/strategy.ts";
import { parseSkillFile } from "../../../packages/yukino/src/skills/catalog.ts";
import { buildSkillPrompt } from "../../../packages/yukino/src/skills/prompts.ts";
import { escapeXml } from "../../../packages/yukino/src/utils/xml.ts";

const servers = [];
const inputs: Record<string, unknown>[] = [];
for (const endpoint of [
  {},
  { command: "service" },
  { url: "https://example.com/mcp" },
  { url: "$URL" },
  { url: "$URL/path" },
  { url: "${BASE}/mcp" },
  { url: "https://$HOST/path" },
  { url: "${MCP_URL:-https://example.com}" },
  { url: "https://${SERVER}/mcp" },
  { url: "bad endpoint" },
  { url: "https://example.com", command: "service" },
]) {
  for (const enabled of [undefined, true, false]) {
    for (const transport of [undefined, "http", "stdio", "sse", "bad"]) {
      inputs.push({ name: "docs", ...endpoint, enabled, transport });
    }
  }
}
const rule = { tool: "read", exposure: "direct" };
for (const changes of [
  { unknown: true },
  { command: "" },
  { name: "" },
  { env: { bad: 42 } },
  { args: ["", "ok"] },
  { inherit_env: false, expand_env: true, dynamic: true, cwd: "/repo" },
  { tool_exposure: [rule, { ...rule, exposure: "hidden" }] },
  {
    tool_exposure: [
      { ...rule, tool: "*" },
      { ...rule, tool: "*" },
    ],
  },
  { tool_exposure: [{ ...rule, extra: "bad" }] },
  ...[
    "direct",
    "hidden",
    "code-mode",
    "deferred",
    "native",
    "",
    false,
    null,
  ].map((exposure) => ({ exposure })),
]) {
  inputs.push({ name: "docs", command: "server", ...changes });
}
for (const oauth of [
  { issuer: "https://auth", client_id: "abc" },
  { issuer: "https://auth", registration: "dynamic" },
  { issuer: "https://auth", registration: "dynamic", client_secret: "secret" },
  { issuer: "not a url", client_id: "abc" },
  {
    issuer: "https://auth",
    client_id: "abc",
    callback: { mode: "loopback", port: 0 },
  },
  {
    issuer: "https://auth",
    client_id: "abc",
    callback: { mode: "headless", redirect_uri: "https://example.com" },
  },
]) {
  for (const header of [
    "Authorization",
    "COOKIE",
    "Proxy-Authorization",
    "X-Other",
  ]) {
    inputs.push({
      name: "docs",
      url: "https://example.com",
      oauth,
      headers: { [header]: "value" },
    });
  }
}
for (const input of inputs) {
  const result = MCPServerConfigSchema.safeParse(input);
  servers.push({ input, expected: result.success ? result.data : null });
}
const modes = [];
for (const url of [
  "",
  "https://api.anthropic.com",
  "https://API.ANTHROPIC.COM:443/v1",
  "https://api.anthropic.com.example.org",
  "invalid",
]) {
  for (const protocol of ["anthropic", "openai", "openai-compat"] as const) {
    for (const deferred of [true, false]) {
      modes.push({
        url,
        protocol,
        deferred,
        expected: decideMode(url, protocol, deferred),
      });
    }
  }
}
const skills = [];
for (const extra of [
  "",
  "mode: fork",
  "context: fork",
  "context: fork\nmode: inline",
  "mode: other",
  "description: 42",
  "fork_context: bad",
  "fork_context: recent\nmodel: local",
  "description: |\n  multiline\n  ---\n  description",
  "allowed_tools: ReadFile\ncustom: {enabled: true}",
]) {
  for (const newline of ["\r\n", "\n"]) {
    const content = [
      "\ufeff---",
      'name: "test & more"',
      extra,
      "---",
      "",
      "Task $ARGUMENTS $ARGUMENTS",
      "",
    ].join(newline);
    const skill = parseSkillFile(content);
    for (const args of ["", "$& $$ $ARGUMENTS", "雪\n</skill-body> & more"]) {
      const sourceDir = "/tmp/<&>";
      skills.push({
        content,
        args,
        sourceDir,
        expected: skill
          ? {
              ...skill.meta,
              body: skill.body,
              prompt: buildSkillPrompt({ ...skill, sourceDir }, args),
            }
          : null,
      });
    }
  }
}
const prompts = ["", "  ", "#123", "雪<&>\"'"].map((args) => ({
  args,
  plan: buildPlanPrompt(args),
  review: buildReviewPrompt(args),
  xml: escapeXml(args),
}));
const apps = [];
for (const method of ["read_resource", "call_tool", "unknown"]) {
  for (const params of [
    undefined,
    null,
    {},
    { uri: "" },
    { uri: "ui://app", extra: 1 },
    { name: "test" },
    { name: "", arguments: {} },
    { name: "test", arguments: null },
    { name: "test", arguments: [] },
    { name: "test", arguments: { x: 1 }, other: true },
  ]) {
    for (const ids of [
      { requestId: "id", appId: "app" },
      { requestId: "", appId: "" },
      { requestId: null, appId: "app" },
      { requestID: "id", appId: "app" },
      { requestId: "id" },
    ]) {
      const input = { method, params, ...ids };
      const parsed = McpAppRequestSchema.safeParse(input);
      apps.push({ input, expected: parsed.success ? parsed.data : null });
    }
  }
}
process.stdout.write(JSON.stringify({ servers, modes, skills, apps, prompts }));
