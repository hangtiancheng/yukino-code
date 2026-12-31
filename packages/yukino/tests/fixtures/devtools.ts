import WebSocket from "ws";
import { z } from "zod";

const Response = z.object({
  id: z.number(),
  error: z.object({ message: z.string() }).optional(),
  result: z.record(z.string(), z.unknown()).optional(),
});
const Event = z.object({
  method: z.string(),
  sessionId: z.string().optional(),
  params: z.unknown().optional(),
});

export function devtools(
  socket: WebSocket,
  onEvent: (event: z.infer<typeof Event>) => void,
) {
  let sequence = 0;
  const pending = new Map<
    number,
    {
      resolve: (value: Record<string, unknown>) => void;
      reject: (error: Error) => void;
    }
  >();
  socket.on("close", () => {
    for (const request of pending.values()) {
      request.reject(new Error("Chrome DevTools connection closed"));
    }
    pending.clear();
  });
  socket.on("message", (bytes: Buffer) => {
    const raw: unknown = JSON.parse(bytes.toString());
    const response = Response.safeParse(raw);
    if (!response.success) {
      onEvent(Event.parse(raw));
      return;
    }
    const { id, error, result } = response.data;
    const waiter = pending.get(id);
    pending.delete(id);
    if (error) {
      waiter?.reject(new Error(error.message));
    } else {
      waiter?.resolve(result ?? {});
    }
  });
  return (
    method: string,
    params: Record<string, unknown> = {},
    sessionId?: string,
  ) =>
    new Promise<Record<string, unknown>>((resolve, reject) => {
      if (socket.readyState !== WebSocket.OPEN) {
        reject(new Error("Chrome DevTools connection is unavailable"));
        return;
      }
      const id = ++sequence;
      pending.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params, sessionId }));
    });
}
