import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";

import yaml from "js-yaml";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import { AppConfigSchema, memoryEnabled } from "@/config/index.js";
import { ProviderConfigSchema } from "@/config/provider-config.js";

const root = resolve(import.meta.dirname, "../../..");
const starter = {
  permission_mode: "default",
  providers: [],
  default_provider: 0,
  enable_memory: false,
  enable_coordinator_mode: false,
  code_mode: { mode: "off", inline_budget: 12000 },
  mcp_servers: [],
  hooks: [],
  sandbox: { enabled: false, auto_allow: false, network_enabled: true },
};
const installers = [
  {
    file: "install.sh",
    pattern: /^\s*cat >"\$CONFIG_FILE" <<'EOF'\n([\s\S]*?)\nEOF$/gm,
    shell: "bash",
    version: ["--version=v1.2.3-rc.1"],
    tag: ["--tag=preview"],
    shortcut: ["--dev"],
    uninstall: ["--uninstall"],
    invalid: ["--tag=../local"],
    help: ["--help"],
  },
  {
    file: "install.ps1",
    pattern: /^\s*\$DefaultConfig = @'\n([\s\S]*?)\n'@$/gm,
    shell: "pwsh",
    version: ["-Version", "v1.2.3-rc.1"],
    tag: ["-Tag", "preview"],
    shortcut: ["-Dev"],
    uninstall: ["-Uninstall"],
    invalid: ["-Tag", "../local"],
    help: ["-Help"],
  },
];

function readTemplate(installer: (typeof installers)[number]) {
  const source = readFileSync(resolve(root, installer.file), "utf8").replaceAll(
    "\r\n",
    "\n",
  );
  const matches = [...source.matchAll(installer.pattern)];
  expect(matches).toHaveLength(1);
  const template = matches[0]?.[1];
  if (!template) {
    throw new Error(`Missing literal config template in ${installer.file}`);
  }
  const data: unknown = yaml.load(template);
  return { template, data, config: AppConfigSchema.parse(data) };
}

describe("installer config templates", () => {
  it.each(installers)(
    "provides safe minimal defaults in $file",
    (installer) => {
      const { template, data, config } = readTemplate(installer);
      expect(data).toEqual(starter);
      expect(config).toEqual(AppConfigSchema.parse(starter));
      expect(memoryEnabled(config)).toBe(false);
      expect(config.providers).toEqual([]);
      expect(config.mcp_servers).toEqual([]);
      expect(config.hooks).toEqual([]);
      expect(template).not.toMatch(
        /api_key|sk-|https?:\/\/|\$|codegraph|pnpm|command:|env:|headers:|mcp_loading|bypassPermissions/,
      );
    },
  );

  it("keeps shell and PowerShell literal YAML and schema results identical", () => {
    const [shell, powershell] = installers.map(readTemplate);
    expect(shell?.template).toBe(powershell?.template);
    expect(shell?.config).toEqual(powershell?.config);
  });

  for (const installer of installers) {
    const { shell, file, version, tag, shortcut, uninstall, invalid, help } =
      installer;
    const available =
      process.platform !== "win32" &&
      !spawnSync(shell, shell === "bash" ? ["--version"] : ["-Version"]).error;
    it.skipIf(!available)(
      `checks installation, failure and uninstall in ${file}`,
      () => {
        const home = mkdtempSync(resolve(tmpdir(), "yukino-install-"));
        const config = resolve(home, ".yukino/config.yaml");
        const log = resolve(home, "npm.log");
        const run = (args: string[], failure = false) => {
          const result = spawnSync(
            shell,
            [
              ...(shell === "pwsh" ? ["-NoProfile", "-File"] : []),
              resolve(root, file),
              ...args,
            ],
            {
              cwd: home,
              env: {
                HOME: home,
                PATH: `${home}:${process.env.PATH}`,
                FAIL: failure ? "1" : "0",
              },
              encoding: "utf8",
            },
          );
          expect(result.error).toBeUndefined();
          return result.status;
        };
        try {
          writeFileSync(
            resolve(home, "npm"),
            '#!/bin/sh\necho "$@" >> "$HOME/npm.log"\nexit "$FAIL"\n',
            { mode: 0o755 },
          );
          expect(run(help)).toBe(0);
          expect(run(invalid)).not.toBe(0);
          expect(run([...version, ...tag])).not.toBe(0);
          expect(existsSync(log)).toBe(false);
          const node = resolve(home, "node");
          writeFileSync(node, "#!/bin/sh\nexit 1\n", { mode: 0o755 });
          expect(run([])).not.toBe(0);
          expect(existsSync(log)).toBe(false);
          expect(existsSync(config)).toBe(false);
          rmSync(node);
          expect(run([], true)).not.toBe(0);
          expect(existsSync(config)).toBe(false);
          expect(run([])).toBe(0);
          expect(yaml.load(readFileSync(config, "utf8"))).toEqual(starter);
          expect(statSync(config).mode & 0o777).toBe(0o600);
          expect(statSync(resolve(home, ".yukino")).mode & 0o777).toBe(0o700);
          writeFileSync(config, "existing");
          for (const args of [version, tag, shortcut, uninstall]) {
            expect(run(args)).toBe(0);
          }
          expect(readFileSync(config, "utf8")).toBe("existing");
          expect(readFileSync(log, "utf8").trim().split("\n")).toEqual([
            ...["latest", "latest", "1.2.3-rc.1", "preview", "dev"].map(
              (target) =>
                `install -g @yukino.js/yukino@${target} --registry=https://registry.npmjs.org/`,
            ),
            "uninstall -g @yukino.js/yukino",
          ]);
          rmSync(config);
          const target = resolve(home, "unrelated");
          symlinkSync(target, config);
          expect(run([])).not.toBe(0);
          expect(existsSync(target)).toBe(false);
        } finally {
          rmSync(home, { recursive: true, force: true });
        }
      },
      30000,
    );
  }

  it.each(installers)(
    "retains full AppConfigSchema refinements for $file",
    (installer) => {
      const { config } = readTemplate(installer);
      expect(
        AppConfigSchema.safeParse({ ...config, mcp_loading: "auto" }).success,
      ).toBe(false);
      for (const server of [
        { name: "missing-endpoint" },
        {
          name: "disabled-both",
          enabled: false,
          command: "binary",
          url: "https://example.test/mcp",
        },
        {
          name: "oauth",
          url: "https://example.test/mcp",
          oauth: { issuer: "https://example.test/auth" },
        },
        {
          name: "rules",
          command: "binary",
          tool_exposure: [
            { tool: "read", exposure: "direct" },
            { tool: "read", exposure: "hidden" },
          ],
        },
      ]) {
        expect(
          AppConfigSchema.safeParse({ ...config, mcp_servers: [server] })
            .success,
        ).toBe(false);
      }
    },
  );

  it("documents the same starter and only disabled opt-in MCP examples", () => {
    const readme = readFileSync(
      resolve(root, "packages/yukino/README.md"),
      "utf8",
    );
    const configuration =
      readme.split("## Configuration\n")[1]?.split("### Telemetry\n")[0] ?? "";
    const blocks = [...configuration.matchAll(/```yaml\n([\s\S]*?)\n```/g)];
    expect(blocks).toHaveLength(3);
    const documentedStarter: unknown = yaml.load(blocks[0]?.[1] ?? "");
    const example: unknown = yaml.load(blocks[1]?.[1] ?? "");
    expect(documentedStarter).toEqual(starter);
    const sampling: unknown = yaml.load(blocks[2]?.[1] ?? "");
    const samplingProvider = ProviderConfigSchema.parse({
      name: "sample",
      protocol: "openai-compat",
      base_url: "https://example.invalid",
      model: "local",
      ...z.record(z.string(), z.unknown()).parse(sampling),
    });
    expect(samplingProvider.sampling_params).toEqual({
      temperature: 0.6,
      top_p: 0.9,
      top_k: 40,
    });
    expect(samplingProvider.sampling_params_by_thinking_level).toEqual({
      off: { temperature: 0.2 },
      high: { temperature: 0.8, top_k: 60 },
    });
    const config = AppConfigSchema.parse(example);
    expect(config.permission_mode).toBe("default");
    expect(config.hooks).toEqual([]);
    expect(config.code_mode).toEqual({ mode: "off", inline_budget: 12000 });
    expect(config.providers).toHaveLength(2);
    expect(config.providers.every((provider) => provider.api_key === "")).toBe(
      true,
    );
    expect(config.mcp_servers).toHaveLength(4);
    expect(config.mcp_servers.every((server) => server.enabled === false)).toBe(
      true,
    );
    expect(config.mcp_servers.map((server) => server.exposure)).toEqual([
      "direct",
      "deferred",
      "code-mode",
      "hidden",
    ]);
  });
});
