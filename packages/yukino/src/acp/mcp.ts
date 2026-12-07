import { isAbsolute } from "node:path";

import { RequestError, type McpServer } from "@agentclientprotocol/sdk";

import { validateMCPEndpoint } from "@/mcp/client.js";
import { MCPServerConfigSchema, type MCPServerConfig } from "@/mcp/config.js";

export function sessionMcpServers(
  servers: McpServer[],
  cwd: string,
): MCPServerConfig[] {
  const names = new Set<string>();
  return servers.map((server) => {
    const { name } = server;
    if (names.has(name) || !name.trim()) {
      throw RequestError.invalidParams(
        { name },
        "MCP server names must be non-empty and unique",
      );
    }
    names.add(name);
    let config: MCPServerConfig;
    if ("command" in server) {
      if (!isAbsolute(server.command)) {
        throw RequestError.invalidParams(
          { name },
          "MCP stdio command must be an absolute path",
        );
      }
      config = {
        name,
        transport: "stdio",
        command: server.command,
        args: server.args,
        cwd,
        env: Object.fromEntries(
          server.env.map(({ name, value }) => [name, value]),
        ),
        inherit_env: false,
        expand_env: false,
      };
    } else {
      if (server.type !== "http") {
        throw RequestError.invalidParams(
          { name },
          "MCP server must use stdio or Streamable HTTP",
        );
      }
      try {
        validateMCPEndpoint(server.url);
      } catch {
        throw RequestError.invalidParams(
          { name },
          "MCP endpoint must be an HTTP(S) URL without credentials",
        );
      }
      config = {
        name,
        transport: "http",
        url: server.url,
        headers: Object.fromEntries(
          server.headers.map(({ name, value }) => [name, value]),
        ),
        inherit_env: false,
        expand_env: false,
      };
    }
    const result = MCPServerConfigSchema.safeParse(config);
    if (!result.success) {
      throw RequestError.invalidParams(
        { name },
        "Invalid MCP server configuration",
      );
    }
    return result.data;
  });
}
