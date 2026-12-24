import { once } from "node:events";
import type { Server } from "node:http";

import type { WebSocketServer } from "ws";

export async function listen(
  server: Server,
  port: number,
  host: string,
): Promise<void> {
  const listening = once(server, "listening");
  server.listen(port, host);
  await listening;
}

export function closeServer(server: Server | WebSocketServer): Promise<void> {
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
