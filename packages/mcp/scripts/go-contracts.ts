import { Client, InMemoryTransport } from "@modelcontextprotocol/client";
import { format } from "prettier";
import { z } from "zod";

import { createServer } from "@/server.js";
import { TOOL_NAMES } from "@/tools/names.js";

const server = createServer();
const client = new Client({ name: "go-contracts", version: "1" });
const [a, b] = InMemoryTransport.createLinkedPair();
try {
  await Promise.all([client.connect(a), server.connect(b)]);
  const { tools } = await client.listTools();
  const contracts = Object.fromEntries(
    tools
      .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
      .map(({ name, inputSchema, annotations, _meta }) => {
        const fields = inputSchema.properties ?? {};
        const describe = (key: string, description: string): void => {
          fields[key] = {
            ...z.looseObject({ description: z.string() }).parse(fields[key]),
            description,
          };
        };

        // Go uses JSONC backend settings and franz-go. MySQL rejects URL overrides.
        if (name === TOOL_NAMES.mysqlTool) {
          delete fields["connection_url"];
        } else if (Object.hasOwn(fields, "connection_url")) {
          describe(
            "connection_url",
            "Connection URL override; otherwise uses the JSON configuration.",
          );
        }
        if (name === TOOL_NAMES.clickhouseTool) {
          describe(
            "database",
            "Database override (clickhouse.database fallback).",
          );
        }
        if (name === TOOL_NAMES.milvusTool) {
          describe(
            "database",
            "Database name injected as dbName in the body (milvus.database fallback).",
          );
        }
        if (name === TOOL_NAMES.kafkaTool) {
          describe(
            "config",
            "franz-go client options: requestTimeout, connectTimeout, retries (integer), retryDelay, acks (-1/0/1), compression, groupId, maxWaitTime, maxBytes, maxBytesPerPartition, autocreateTopics, nested tls (ca_file/cert_file/key_file/server_name/insecure_skip_verify) and sasl (mechanism/username/password/token). Legacy librdkafka keys are rejected.",
          );
        }
        return [name, { inputSchema, annotations, _meta }];
      }),
  );
  process.stdout.write(
    await format(JSON.stringify(contracts, null, 2), { parser: "json" }),
  );
} finally {
  await Promise.all([client.close(), server.close()]);
}
