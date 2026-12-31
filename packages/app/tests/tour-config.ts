import { join } from "node:path";

import { ENV_KEY_MAP, ProviderConfigSchema } from "@yukino.js/yukino/config";
import yaml from "js-yaml";
import { z } from "zod";

const providerSchema = z.object(ProviderConfigSchema.shape);

export function tourConfig(source: string, fixture: string) {
  let config: unknown;
  try {
    config = yaml.load(source);
  } catch {
    // YAML errors can include source lines containing credentials.
    throw new Error("Invalid YAML in ~/.yukino/config.yaml");
  }
  const { providers } = z
    .object({
      providers: z.array(z.looseObject({ name: z.string() })),
    })
    .parse(config);
  const selected = ["ds-anthropic", "ds-openai"].map((name) => {
    const matches = providers.filter((entry) => entry.name === name);
    const provider = providerSchema.safeParse(matches[0]);
    if (matches.length !== 1 || !provider.success) {
      throw new Error(
        `Expected one valid ${name} provider in ~/.yukino/config.yaml`,
      );
    }
    if (
      (name === "ds-anthropic") !==
      (provider.data.protocol === "anthropic")
    ) {
      throw new Error(`Unexpected protocol for ${name}`);
    }
    return provider.data;
  });
  const providerEnv: Record<string, string> = {};
  for (const provider of selected) {
    const key = ENV_KEY_MAP[provider.protocol];
    const value = process.env[key];
    if (provider.api_key === undefined && value !== undefined) {
      providerEnv[key] = value;
    }
  }
  const content = yaml.dump(
    {
      providers: selected,
      default_provider: 0,
      permission_mode: "default",
      enable_memory: false,
      theme: "light",
      hooks: [],
      mcp_servers: [
        {
          name: "fixture",
          command: process.execPath,
          args: [join(fixture, "mcp-server.cjs")],
        },
      ],
    },
    { noRefs: true, lineWidth: -1 },
  );
  return { content, providerEnv };
}

export function tourEnvironment(home: string): Record<string, string> {
  const env: Record<string, string> = {
    HOME: home,
    USERPROFILE: home,
    ZDOTDIR: home,
    GIT_CONFIG_NOSYSTEM: "1",
    YUKINO_LOG_LEVEL: "debug",
  };
  for (const key of [
    "PATH",
    "SystemRoot",
    "ComSpec",
    "PATHEXT",
    "TEMP",
    "TMP",
    "TMPDIR",
    "DISPLAY",
    "WAYLAND_DISPLAY",
    "XDG_RUNTIME_DIR",
    "XAUTHORITY",
    "LANG",
    "LC_ALL",
  ]) {
    const value = process.env[key];
    if (value !== undefined) {
      env[key] = value;
    }
  }
  if (process.platform !== "win32") {
    env.SHELL = "/bin/sh";
  }
  return env;
}
