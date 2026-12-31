import { AtSignIcon, SquareSlashIcon, TerminalIcon } from "lucide-react";

import { Button } from "#/components/ui/button.js";
import type { ConnectionStatus } from "#/types.js";

export interface WelcomeInfo {
  session: string;
  connection: ConnectionStatus;
  onHelp: () => void;
}

export function Welcome({ session, connection, onHelp }: WelcomeInfo) {
  const ready = connection === "connected" && !!session;
  return (
    <section className="flex flex-1 flex-col items-center justify-center gap-4 py-8 text-center">
      <span aria-hidden="true" className="brand-mark size-16 sm:size-20" />
      <h1 className="text-2xl font-semibold tracking-tight text-bright sm:text-3xl">
        {ready ? "What should we work on?" : "Connecting to Yukino…"}
      </h1>
      {ready && (
        <div className="flex flex-col items-center justify-center gap-3 text-[13px] text-muted sm:flex-row sm:gap-4">
          <Button
            variant="outline"
            size="lg"
            className="gap-2 rounded-full bg-panel px-3 text-[13px]"
            onClick={onHelp}
          >
            <SquareSlashIcon className="text-accent" />
            Browse commands
          </Button>
          <div className="flex items-center gap-2 sm:gap-4">
            <span className="flex items-center gap-1.5 px-2 py-1">
              <AtSignIcon className="size-4" />
              Mention files
            </span>
            <span className="flex items-center gap-1.5 px-2 py-1">
              <TerminalIcon className="size-4" />
              Use ! for shell
            </span>
          </div>
        </div>
      )}
    </section>
  );
}
