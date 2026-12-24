import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { createToolRegistry } from "../../../packages/yukino/src/bootstrap/tool-registry.ts";
import { MCPClient } from "../../../packages/yukino/src/mcp/client.ts";
import type { MCPServerConfig } from "../../../packages/yukino/src/mcp/config.ts";
import { MCPManager } from "../../../packages/yukino/src/mcp/manager.ts";
import { prepareRuntimeMCPServer } from "../../../packages/yukino/src/mcp/registration.ts";
import { MCPToolWrapper } from "../../../packages/yukino/src/mcp/tool-wrapper.ts";
import { createAgentRuntime } from "../../../packages/yukino/src/runtime/factory.ts";
import { captureSessionRuntimeState } from "../../../packages/yukino/src/runtime/session-state.ts";
import { TaskList } from "../../../packages/yukino/src/todo/index.ts";

const sources = process.argv.includes("--sources");
if (sources || process.argv.includes("--runtime")) {
  const cwd = mkdtempSync(join(tmpdir(), "yukino-registry-"));
  try {
    const runtime = await createAgentRuntime({
      provider: {
        name: "local",
        protocol: "openai-compat",
        model: "local",
        base_url: "http://127.0.0.1:1/v1",
        api_key: "local-test",
      },
      cwd,
      enableCoordinatorMode: false,
      memoryEnabled: false,
      persist: false,
      askUser: () => Promise.resolve({}),
    });
    try {
      if (sources) {
        const manager = new MCPManager({
          authorizeProject: (source) => source.projectRoot === "/repo",
        });
        const servers: ["global" | "project" | "runtime", MCPServerConfig][] = [
          [
            "global",
            {
              name: "docs",
              command: "docs",
              args: [],
              env: { LANG: "en" },
              exposure: "direct",
              tool_exposure: [{ tool: "find", exposure: "deferred" }],
            },
          ],
          [
            "global",
            {
              name: "api",
              url: "https://example.org",
              transport: "http",
              oauth: {
                issuer: "https://issuer.example.org",
                client_id: "id",
                callback: { mode: "loopback", port: 0 },
              },
            },
          ],
          [
            "project",
            {
              name: "repo",
              url: "https://example.org",
              inherit_env: false,
              cwd: "/repo",
            },
          ],
          [
            "runtime",
            prepareRuntimeMCPServer({
              name: "live",
              url: "https://example.org",
              headers: { "X-Key": "abc" },
            }),
          ],
        ];
        const names = new Set<string>();
        for (const [scope, config] of servers) {
          await manager.registerServer(
            config,
            scope === "runtime"
              ? manager.createRuntimeSource("test", () => true)
              : manager.createSource(scope, "test", config.cwd),
          );
          const wrapper = new MCPToolWrapper(
            new MCPClient(config),
            config.name,
            {
              name: "find",
              description: "Search",
              inputSchema: { type: "object", properties: {} },
            },
          );
          runtime.registry.register(wrapper);
          names.add(wrapper.name);
        }
        process.stdout.write(
          JSON.stringify(
            captureSessionRuntimeState({
              ...runtime,
              mcpManager: manager,
            }).tools.filter((tool) => names.has(tool.name)),
          ),
        );
      } else {
        process.stdout.write(
          JSON.stringify(
            runtime.registry.listTools().map((tool) => tool.schema()),
          ),
        );
      }
    } finally {
      await runtime.dispose();
    }
  } finally {
    rmSync(cwd, { recursive: true, force: true });
  }
} else {
  const contracts = [];
  for (const interactionMode of ["interactive", "non-interactive"] as const) {
    for (const mode of ["off", "on", "only"] as const) {
      const registry = createToolRegistry(new TaskList(), {
        interactionMode,
        codeMode: { mode, inline_budget: 12000 },
      });
      contracts.push({
        interactionMode,
        mode,
        tools: registry.listTools().map((tool) => tool.schema()),
        protocols: Object.fromEntries(
          (["anthropic", "openai", "openai-compat"] as const).map(
            (protocol) => [protocol, registry.getAllSchemas(protocol)],
          ),
        ),
      });
    }
  }
  process.stdout.write(JSON.stringify(contracts));
}
