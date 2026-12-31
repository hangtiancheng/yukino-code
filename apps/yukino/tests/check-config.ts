import {
  AppConfigSchema,
  ProjectConfigSchema,
  HookConfigSchema,
  ProviderConfigSchema,
  ProviderCacheSchema,
  ProviderWarmingSchema,
  ResourceSettingsSchema,
  ExtensionConfigSchema,
  validateMcpServers,
} from "../../../packages/yukino/src/config/index.ts";
import {
  MCPServerConfigSchema,
  MCPOAuthConfigSchema,
} from "../../../packages/yukino/src/mcp/config.ts";

type Fields = Record<string, unknown>;
const project = process.argv.includes("--project");
const cases: { input: Fields; valid: boolean }[] = [];
function check(input: Fields) {
  if (project) {
    cases.push({ input, valid: ProjectConfigSchema.safeParse(input).success });
    return;
  }
  const parsed = AppConfigSchema.safeParse(input);
  let valid = parsed.success;
  if (parsed.success) {
    try {
      validateMcpServers(parsed.data);
    } catch {
      valid = false;
    }
  }
  cases.push({ input, valid });
}
function vary(
  shape: Fields,
  base: Fields = {},
  wrap: (record: Fields) => Fields = (value) => value,
) {
  check(wrap(base));
  for (const key of [...Object.keys(shape), "unknown"]) {
    for (const value of [
      undefined,
      null,
      false,
      true,
      {},
      [],
      ["x"],
      { x: "y" },
      -1,
      0,
      1,
      1.25,
      2 ** 53,
      "",
      "x",
      "on",
      "off",
      "high",
      "plan",
      "http",
      "stdio",
      "https://example.org",
    ]) {
      const record: Fields = { ...base, [key]: value };
      if (value === undefined) {
        Reflect.deleteProperty(record, key);
      }
      check(wrap(record));
    }
  }
}
vary(project ? ProjectConfigSchema.shape : AppConfigSchema.shape);
const provider = {
  name: "local",
  protocol: "anthropic",
  base_url: "https://example.org",
  model: "m",
};
if (project) {
  vary(
    ProjectConfigSchema.shape.providers.unwrap().element.shape,
    provider,
    (p) => ({ providers: [p] }),
  );
} else {
  vary(ProviderConfigSchema.shape, provider, (p) => ({ providers: [p] }));
  vary(ProviderCacheSchema.shape, {}, (cache) => ({
    providers: [{ ...provider, cache }],
  }));
  vary(ProviderWarmingSchema.shape, {}, (warming) => ({
    providers: [{ ...provider, warming }],
  }));
}
vary(AppConfigSchema.shape.limits.unwrap().shape, {}, (limits) => ({ limits }));
vary(AppConfigSchema.shape.sandbox.unwrap().shape, {}, (sandbox) => ({
  sandbox,
}));
for (const key of ["skills", "prompts", "workflow"]) {
  vary(ResourceSettingsSchema.shape, {}, (fields) => ({ [key]: fields }));
}
vary(ExtensionConfigSchema.shape, { name: "sample" }, (extension) => ({
  extensions: [extension],
}));
const hookBase = {
  event: "pre_send",
  action: { type: "command" },
  ...(project ? { id: "check" } : {}),
};
vary(
  project
    ? ProjectConfigSchema.shape.hooks.unwrap().element.shape
    : HookConfigSchema.shape,
  hookBase,
  (hook) => ({ hooks: [hook] }),
);
vary(HookConfigSchema.shape.action.shape, { type: "command" }, (action) => ({
  hooks: [{ ...hookBase, action }],
}));
for (const endpoint of [{ command: "test" }, { url: "https://example.org" }]) {
  vary(
    MCPServerConfigSchema.shape,
    { name: "test", ...endpoint },
    (server) => ({ mcp_servers: [server] }),
  );
}
vary(
  MCPOAuthConfigSchema.shape,
  { issuer: "https://example.org", client_id: "id" },
  (oauth) => ({
    mcp_servers: [{ name: "test", url: "https://example.org", oauth }],
  }),
);
process.stdout.write(JSON.stringify(cases));
