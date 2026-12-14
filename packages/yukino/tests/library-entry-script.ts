async function script() {
  const entry = process.env.YUKINO_LIB_ENTRY;
  if (!entry) {
    throw new Error("Missing YUKINO_LIB_ENTRY");
  }
  const m: unknown = await import(entry);
  if (!m || typeof m !== "object" || !("version" in m)) {
    throw new Error("Missing library version");
  }
  const symbols = [
    "Agent",
    "ToolRegistry",
    "MCPManager",
    "PermissionChecker",
    "loadConfig",
    "createClient",
    "buildSystemPrompt",
    "TeamManager",
    "TodoWriteTool",
    "TeamTodoWriteTool",
    "TaskStopTool",
    "TaskStore",
    "recover",
    "runPrintMode",
    "RemoteServer",
    "createAgentSession",
    "AgentSession",
    "SessionManager",
    "ComputerUseTool",
    "processImage",
    "defaultSyntaxTheme",
    "createTelemetryRuntime",
    "parseExporterTypes",
  ];
  for (const namespace of ["Remote", "Tools", "Config", "Conversation"]) {
    if (namespace in m) {
      throw new Error(`Unexpected namespace export: ${namespace}`);
    }
  }
  console.log(
    JSON.stringify({
      totalExports: Object.keys(m).length,
      version: m.version,
      symbols: Object.fromEntries(
        symbols.map((k) => [k, typeof Reflect.get(m, k)]),
      ),
    }),
  );
}

await script();
