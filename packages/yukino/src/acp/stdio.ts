import { Readable, Writable } from "node:stream";

import { ndJsonStream } from "@agentclientprotocol/sdk";

import { AcpAgent } from "@/acp/agent.js";
import type { InvocationOptions } from "@/cli.js";

export async function runAcpMode(
  options: InvocationOptions = {},
): Promise<void> {
  const host = new AcpAgent(options);
  const { stdin, stdout, stderr } = process;
  const write = stdout.write.bind(stdout);
  const transport = new Writable({ write });
  // Node and DOM declare different Web Stream types for the same runtime object.
  // eslint-disable-next-line @typescript-eslint/consistent-type-assertions
  const input = Readable.toWeb(stdin) as unknown as ReadableStream<Uint8Array>;
  const connection = host
    .createApp()
    .connect(ndJsonStream(Writable.toWeb(transport), input));
  stdout.write = stderr.write.bind(stderr);
  const onOutputError = (error: Error): void => {
    connection.close(error);
  };
  const onInterrupt = (): void => {
    process.exitCode = 130;
    connection.close();
  };
  const onTerminate = (): void => {
    process.exitCode = 143;
    connection.close();
  };
  stdout.on("error", onOutputError);
  process.once("SIGINT", onInterrupt);
  process.once("SIGTERM", onTerminate);
  try {
    await connection.closed;
  } finally {
    try {
      await host.dispose();
    } finally {
      process.off("SIGINT", onInterrupt);
      process.off("SIGTERM", onTerminate);
      stdout.off("error", onOutputError);
      stdout.write = write;
    }
  }
}
