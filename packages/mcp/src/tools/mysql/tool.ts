import type { FieldPacket } from "mysql2";
import { createConnection } from "mysql2/promise";

import { loadConfig } from "@/shared/config.js";
import { TOOL_NAMES } from "@/tools/names.js";
import {
  operationError,
  operationResult,
  requireConnection,
  sqlInputSchema,
  unrestrictedAnnotations,
} from "@/tools/operations/shared.js";
import type { ToolModule } from "@/tools/types.js";

function connectionOptions(raw: string) {
  try {
    const url = new URL(raw);
    if (
      url.protocol !== "mysql:" ||
      !url.hostname ||
      url.hash ||
      url.port === "0"
    ) {
      throw new Error();
    }
    const seen = new Set<string>();
    let ssl: { rejectUnauthorized: true; verifyIdentity: true } | undefined;
    for (const [key, value] of url.searchParams) {
      if (!value || seen.has(key)) {
        throw new Error();
      }
      seen.add(key);
      if (key === "ssl") {
        if (value === "true") {
          ssl = { rejectUnauthorized: true, verifyIdentity: true };
        } else if (value !== "false") {
          throw new Error();
        }
      } else if (key === "timezone") {
        if (!/^(?:local|Z|[ +-](?:[01]\d|2[0-3]):[0-5]\d)$/.test(value)) {
          throw new Error();
        }
      } else if (key !== "socketPath") {
        throw new Error();
      }
    }
    url.searchParams.delete("ssl");
    return { uri: url.href, ssl };
  } catch {
    throw new Error("Invalid MySQL connection URL");
  }
}

export const mysqlModule: ToolModule = {
  name: "mysql",
  register(server) {
    server.registerTool(
      TOOL_NAMES.mysqlTool,
      {
        title: "MySQL",
        description:
          "Execute arbitrary MySQL SQL with full connection privileges: queries, writes, DDL, transactions, administration and multiple statements. Put a complete transaction in one call. Optional ? parameters are supported. Returns query rows or mutation result headers and field metadata for all statements. Uses MYSQL_URL or connection_url.",
        inputSchema: sqlInputSchema,
        annotations: unrestrictedAnnotations,
      },
      async ({ connection_url, sql, params }, extra) => {
        try {
          const url = requireConnection(
            connection_url,
            loadConfig().mysql.url,
            "MYSQL_URL",
          );
          const client = await createConnection({
            ...connectionOptions(url),
            multipleStatements: true,
            supportBigNumbers: true,
            bigNumberStrings: true,
            connectTimeout: 10_000,
          });
          const signal = extra.mcpReq.signal;
          let destroyed = false;
          const abort = () => {
            destroyed = true;
            client.destroy();
          };

          signal.addEventListener("abort", abort, { once: true });
          try {
            signal.throwIfAborted();
            const [results, fields] = await client.query(sql, params);
            return operationResult({
              results,
              fields: normalizeFields(fields),
            });
          } finally {
            signal.removeEventListener("abort", abort);
            if (!destroyed) {
              await client.end();
            }
          }
        } catch (error) {
          return operationError(TOOL_NAMES.mysqlTool, error);
        }
      },
    );
  },
};

// Publish protocol metadata, rather than mysql2's private packet buffers and
// offsets. This representation is shared by the TypeScript and Go servers.
function normalizeFields(fields: unknown): unknown {
  if (fields === undefined || fields === null) {
    return fields;
  }
  if (Array.isArray(fields)) {
    return fields.map(normalizeFields);
  }
  const field = fields as FieldPacket;
  return {
    catalog: field.catalog,
    schema: field.schema,
    name: field.name,
    orgName: field.orgName,
    table: field.table,
    orgTable: field.orgTable,
    characterSet: field.characterSet,
    columnLength: field.columnLength,
    type: field.columnType ?? field.type,
    flags: field.flags,
    decimals: field.decimals,
  };
}
