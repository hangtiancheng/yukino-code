import { REMOTE_AUTH_REQUIRED } from "#/constants.js";
import type { ConnectionStatus } from "#/types.js";

export interface WelcomeInfo {
  session: string;
  cwd: string;
  connection: ConnectionStatus;
}

export function Welcome({ session, cwd, connection }: WelcomeInfo) {
  const ready = connection === "connected" && !!session;
  return (
    <section className="border-b border-border pt-8 pb-7 sm:pt-15 sm:pb-9">
      <div className="flex items-center gap-3">
        <img
          src="/h-mark.svg"
          alt=""
          width={36}
          height={36}
          className="shrink-0"
        />
        <h1 className="text-2xl font-semibold tracking-tight text-bright">
          Yukino
        </h1>
      </div>
      {ready && cwd && (
        <p className="mt-2 font-mono text-xs text-muted">{cwd}</p>
      )}
      <p className="mt-4 max-w-prose text-sm text-base">
        {connection === "unauthorized" ? (
          REMOTE_AUTH_REQUIRED
        ) : ready ? (
          <>
            Describe a task or type{" "}
            <kbd className="font-mono text-accent">/help</kbd> to see available
            commands.
          </>
        ) : (
          "Connecting to the agent…"
        )}
      </p>
    </section>
  );
}
