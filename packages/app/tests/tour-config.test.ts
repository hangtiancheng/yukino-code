import { join } from "node:path";

import { AppConfigSchema } from "@yukino.js/yukino/config";
import yaml from "js-yaml";
import { expect, test, vi } from "vitest";

import { tourConfig, tourEnvironment } from "./tour-config.ts";

const providers = `providers:
  - { name: ds-openai, protocol: openai-compat, base_url: https://openai.example, model: test, api_key: "key: #1" }
  - { name: unused, protocol: openai, base_url: https://unused.example, model: test, api_key: unused-key }
  - { name: ds-anthropic, protocol: anthropic, base_url: https://anthropic.example, model: test, api_key: "key: #2" }
`;

test.each(["[]", "[{ name: user, command: user-server }]"])(
  "isolates the tour with mcp_servers: %s",
  (servers) => {
    const fixture = "tmp dir: #1";
    const { content, providerEnv } = tourConfig(
      `${providers}
default_provider: 1
mcp_servers: ${servers}
hooks: [{ command: user-hook }]
permission_mode: bypassPermissions
shell_command_prefix: user-command
extensions: [{ path: user-extension }]
env: { PRIVATE: unrelated }
`,
      fixture,
    );
    expect(providerEnv).toEqual({});
    const config = AppConfigSchema.parse(yaml.load(content));
    expect(
      config.providers.map(({ name, api_key }) => [name, api_key]),
    ).toEqual([
      ["ds-anthropic", "key: #2"],
      ["ds-openai", "key: #1"],
    ]);
    expect(config.default_provider).toBe(0);
    expect(config.permission_mode).toBe("default");
    expect(config.hooks).toEqual([]);
    expect(config.extensions).toBeUndefined();
    expect(config.shell_command_prefix).toBeUndefined();
    expect(config.env).toBeUndefined();
    expect(config.mcp_servers).toHaveLength(1);
    expect(config.mcp_servers[0]).toMatchObject({
      name: "fixture",
      command: process.execPath,
      args: [join(fixture, "mcp-server.cjs")],
    });
  },
);

test("fails before launch for missing providers or malformed YAML without printing credentials", () => {
  expect(() => tourConfig("providers: []", ".")).toThrow(/ds-anthropic/);
  expect(() => tourConfig("api_key: [secret", ".")).toThrow(
    /^Invalid YAML in ~.*config.yaml$/,
  );
});

test("keeps user startup scripts and Git overrides out of the fixture", () => {
  const env = tourEnvironment("fixture-home");
  expect(env.HOME).toBe("fixture-home");
  expect(env.USERPROFILE).toBe(env.HOME);
  expect(env.ZDOTDIR).toBe(env.HOME);
  expect(env.BASH_ENV).toBeUndefined();
  expect(env.GIT_CONFIG_GLOBAL).toBeUndefined();
  expect(env.NODE_OPTIONS).toBeUndefined();
});

test("forwards only provider keys missing from the selected entries", () => {
  vi.stubEnv("OPENAI_API_KEY", "fallback");
  vi.stubEnv("ANTHROPIC_API_KEY", "unused");
  try {
    const { providerEnv, content } = tourConfig(
      providers.replace(', api_key: "key: #1"', ""),
      ".",
    );
    expect(providerEnv).toEqual({ OPENAI_API_KEY: "fallback" });
    expect(content).not.toContain("fallback");
  } finally {
    vi.unstubAllEnvs();
  }
});
