import { once } from "node:events";
import { createServer, type Server } from "node:http";

import { DEFAULT_MAX_MESSAGE_BYTES } from "@agentclientprotocol/sdk";
import { createNodeWebSocketUpgradeHandler } from "@agentclientprotocol/sdk/experimental/node";
import { AcpServer } from "@agentclientprotocol/sdk/experimental/server";
import { WebSocketServer } from "ws";

import { AcpAgent } from "@/acp/agent.js";
import {
  ACP_WEBSOCKET_DEFAULT_ADDRESS,
  ACP_WEBSOCKET_LOOPBACK_REQUIRED,
  ACP_WEBSOCKET_NOT_BOUND,
  ACP_WEBSOCKET_PATH,
  ACP_WEBSOCKET_PORT,
} from "@/acp/constants.js";
import type { InvocationOptions } from "@/cli.js";
import { parseRemoteAddress } from "@/remote/address.js";
import { LOOPBACK_HOSTS, WEBSOCKET_TOKEN_PARAM } from "@/remote/constants.js";
import {
  authorizeWebSocketRequest,
  createWebSocketAccessToken,
  rejectWebSocketUpgrade,
} from "@/remote/websocket-security.js";

export interface AcpWebSocketServerHandle {
  url: string;
  close(): Promise<void>;
}

export function parseAcpWebSocketAddress(
  address = ACP_WEBSOCKET_DEFAULT_ADDRESS,
): { host: string; port: number } {
  const binding = parseRemoteAddress(address, {
    defaultPort: ACP_WEBSOCKET_PORT,
    allowEphemeral: true,
  });
  if (!LOOPBACK_HOSTS.has(binding.host)) {
    throw new Error(ACP_WEBSOCKET_LOOPBACK_REQUIRED);
  }
  return binding;
}

function closeServer(server: Server | WebSocketServer): Promise<void> {
  return new Promise<void>((resolve, reject) => {
    server.close((error) => {
      if (error) {
        reject(error);
      } else {
        resolve();
      }
    });
  });
}

export async function startAcpWebSocketServer(
  address?: string,
  options: InvocationOptions = {},
): Promise<AcpWebSocketServerHandle> {
  const binding = parseAcpWebSocketAddress(address);
  const accessToken = createWebSocketAccessToken();
  const disposing = new Set<Promise<void>>();
  const acpServer = new AcpServer({
    createAgent: () => {
      const host = new AcpAgent(options);
      return host.createApp().onConnect((connection) => {
        const cleanup = connection.closed.then(() => host.dispose());
        disposing.add(cleanup);
        void cleanup.then(() => {
          disposing.delete(cleanup);
        });
      });
    },
  });
  const webSockets = new WebSocketServer({
    noServer: true,
    maxPayload: DEFAULT_MAX_MESSAGE_BYTES,
  });
  const upgrade = createNodeWebSocketUpgradeHandler(acpServer, webSockets);
  let closing: Promise<void> | undefined;
  const http = createServer((_request, response) => {
    response.writeHead(404);
    response.end();
  });
  http.on("upgrade", (request, socket, head) => {
    if (closing) {
      socket.destroy();
      return;
    }
    const authorization = authorizeWebSocketRequest(
      request,
      ACP_WEBSOCKET_PATH,
      accessToken,
    );
    if (!authorization.allowed) {
      rejectWebSocketUpgrade(socket, authorization);
      return;
    }
    upgrade(request, socket, head);
  });

  const listening = once(http, "listening");
  http.listen(binding);
  await listening;
  const bound = http.address();
  if (bound === null || typeof bound === "string") {
    await closeServer(http);
    throw new Error(ACP_WEBSOCKET_NOT_BOUND);
  }
  const host = bound.family === "IPv6" ? `[${bound.address}]` : bound.address;
  const url = new URL(
    `ws://${host}:${String(bound.port)}${ACP_WEBSOCKET_PATH}`,
  );
  url.searchParams.set(WEBSOCKET_TOKEN_PARAM, accessToken);
  return {
    url: url.href,
    close() {
      closing ??= (async () => {
        const httpClosed = closeServer(http);
        http.closeAllConnections();
        const acpClosed = acpServer.close().finally(async () => {
          await Promise.all([closeServer(webSockets), ...disposing]);
        });
        await Promise.all([httpClosed, acpClosed]);
      })();
      return closing;
    },
  };
}

export async function runAcpWebSocket(
  address?: string,
  options: InvocationOptions = {},
): Promise<void> {
  const server = await startAcpWebSocketServer(address, options);
  const stopped = Promise.withResolvers<undefined>();
  const onInterrupt = (): void => {
    process.exitCode = 130;
    stopped.resolve(undefined);
  };
  const onTerminate = (): void => {
    process.exitCode = 143;
    stopped.resolve(undefined);
  };
  process.once("SIGINT", onInterrupt);
  process.once("SIGTERM", onTerminate);
  try {
    process.stderr.write(`ACP WebSocket listening at ${server.url}\n`);
    await stopped.promise;
  } finally {
    try {
      await server.close();
    } finally {
      process.off("SIGINT", onInterrupt);
      process.off("SIGTERM", onTerminate);
    }
  }
}
