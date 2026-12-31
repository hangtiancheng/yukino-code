import { Client, InMemoryTransport } from "@modelcontextprotocol/client";
import { format } from "prettier";

import { createServer } from "@/server.js";

process.env["YUKINO_DOCS_DIR"] = "{{docs_dir}}";
const server = createServer();
const client = new Client({ name: "go-contracts", version: "1" });
const [a, b] = InMemoryTransport.createLinkedPair();
try {
  await Promise.all([client.connect(a), server.connect(b)]);
  const { tools } = await client.listTools();
  const contracts = Object.fromEntries(
    tools
      .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
      .map(({ name, title, description, inputSchema, annotations, _meta }) => [
        name,
        { title, description, inputSchema, annotations, _meta },
      ]),
  );
  process.stdout.write(
    await format(JSON.stringify(contracts, null, 2), { parser: "json" }),
  );
} finally {
  await Promise.all([client.close(), server.close()]);
}
