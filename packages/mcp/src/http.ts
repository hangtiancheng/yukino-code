import { isIPv4 } from "node:net";

import { WebStandardStreamableHTTPServerTransport } from "@modelcontextprotocol/server";
import { H3, serve } from "h3";

import { createServer } from "./server.js";
import { logger } from "./shared/logger.js";

export interface HttpServerHandle {
  readonly url: string;
  close(): Promise<void>;
}

function isLoopback(address: string): boolean {
  const ip = address.toLowerCase().replace(/^::ffff:/, "");
  return (
    ip === "localhost" ||
    ip === "::1" ||
    ip === "[::1]" ||
    (isIPv4(ip) && ip.startsWith("127."))
  );
}

function allowRequest(request: Request, localAddress: string): boolean {
  const host = request.headers.get("host");
  if (
    isLoopback(localAddress) &&
    (!host || !isLoopback(host.replace(/:\d+$/, "")))
  ) {
    return false;
  }
  const site = request.headers.get("sec-fetch-site");
  if (site) {
    return site === "same-origin" || site === "none";
  }
  const origin = request.headers.get("origin");
  return !origin || (URL.canParse(origin) && new URL(origin).host === host);
}

export async function startHttpServer(
  host: string,
  port: number,
): Promise<HttpServerHandle> {
  const app = new H3();

  app.post("/mcp", async (event) => {
    if (
      !allowRequest(
        event.req,
        event.req.runtime?.node?.req.socket.localAddress ?? host,
      )
    ) {
      return new Response("Forbidden", { status: 403 });
    }
    const server = createServer();
    const transport = new WebStandardStreamableHTTPServerTransport({
      enableJsonResponse: true,
    });
    await server.connect(transport);
    try {
      return await transport.handleRequest(event.req);
    } finally {
      await transport.close();
      await server.close();
    }
  });

  app.all(
    "/mcp",
    () =>
      new Response(JSON.stringify({ error: "Method Not Allowed" }), {
        status: 405,
        headers: { "content-type": "application/json", allow: "POST" },
      }),
  );

  const server = serve(app, {
    hostname: host,
    port,
    silent: true,
    gracefulShutdown: false,
  });
  await server.ready();
  const url = server.url ?? `http://${host}:${String(port)}/`;
  logger.info(
    {
      host,
      port,
      streamableHttp: "POST /mcp",
    },
    "MCP HTTP server listening",
  );

  return {
    url,
    async close(): Promise<void> {
      await server.close(true);
    },
  };
}
