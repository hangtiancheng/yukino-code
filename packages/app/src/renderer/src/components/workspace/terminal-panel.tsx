import "@xterm/xterm/css/xterm.css";

import { Button } from "@renderer/components/ui/button";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal, type ITheme } from "@xterm/xterm";
import { RotateCwIcon, TerminalIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

function getTheme(element: HTMLElement): ITheme {
  const style = getComputedStyle(element);
  const color = (token: string): string =>
    style.getPropertyValue(`--catppuccin-color-${token}`).trim();
  return {
    background: color("mantle"),
    foreground: color("text"),
    cursor: color("mauve"),
    cursorAccent: color("mantle"),
    selectionBackground: color("surface2"),
    black: color("surface1"),
    red: color("red"),
    green: color("green"),
    yellow: color("yellow"),
    blue: color("blue"),
    magenta: color("mauve"),
    cyan: color("teal"),
    white: color("subtext0"),
    brightBlack: color("surface2"),
    brightRed: color("red"),
    brightGreen: color("green"),
    brightYellow: color("yellow"),
    brightBlue: color("blue"),
    brightMagenta: color("pink"),
    brightCyan: color("sky"),
    brightWhite: color("text"),
  };
}

function TerminalSession({
  cwd,
  dark,
  onRestart,
}: {
  cwd: string;
  dark: boolean;
  onRestart: () => void;
}): React.JSX.Element {
  const host = useRef<HTMLDivElement>(null);
  const instance = useRef<Terminal>(null);
  const [status, setStatus] = useState<string | null>("Starting shell…");
  const [ended, setEnded] = useState(false);

  useEffect(() => {
    const element = host.current;
    if (!element) {
      return;
    }
    const id = crypto.randomUUID();
    const terminal = new Terminal({
      cursorBlink: true,
      cursorStyle: "bar",
      cursorInactiveStyle: "bar",
      fontFamily: 'ui-monospace, "SFMono-Regular", Consolas, monospace',
      fontSize: 12,
      lineHeight: 1.2,
      scrollback: 3000,
      theme: getTheme(element),
    });
    instance.current = terminal;
    const fit = new FitAddon();
    terminal.loadAddon(fit);
    terminal.open(element);

    let disposed = false;
    let started = false;
    let ready = false;
    const finish = (message: string): void => {
      ready = false;
      terminal.options.disableStdin = true;
      setStatus(message);
      setEnded(true);
    };
    const unsubscribe = window.electronApi.onTerminalEvent((eventId, event) => {
      if (eventId !== id) {
        return;
      }
      switch (event.type) {
        case "output":
          terminal.write(event.text, () => {
            if (!disposed) {
              window.electronApi.terminalAck(id);
            }
          });
          break;
        case "ready":
          ready = true;
          setStatus(null);
          if (element.offsetWidth && element.offsetHeight) {
            terminal.focus();
          }
          break;
        case "error":
          finish(event.message);
          break;
        case "exit":
          finish(
            event.signal
              ? `Shell stopped (${event.signal})`
              : `Shell exited (${event.code ?? "unknown"})`,
          );
          break;
      }
    });
    const data = terminal.onData((text) => {
      if (ready) {
        window.electronApi.terminalInput(id, text);
      }
    });
    const resize = terminal.onResize((size) => {
      if (started) {
        window.electronApi.terminalResize(id, size);
      }
    });
    const observer = new ResizeObserver(() => {
      if (!element.offsetWidth || !element.offsetHeight) {
        return;
      }
      fit.fit();
      if (!started) {
        started = true;
        void window.electronApi
          .terminalOpen(id, cwd, { cols: terminal.cols, rows: terminal.rows })
          .then(() => {
            if (disposed) {
              window.electronApi.terminalClose(id);
            }
          })
          .catch((error: unknown) => {
            if (!disposed) {
              finish(error instanceof Error ? error.message : String(error));
            }
          });
      }
    });
    observer.observe(element);

    return () => {
      disposed = true;
      observer.disconnect();
      unsubscribe();
      data.dispose();
      resize.dispose();
      terminal.dispose();
      instance.current = null;
      if (started) {
        window.electronApi.terminalClose(id);
      }
    };
  }, [cwd]);

  useEffect(() => {
    if (host.current && instance.current) {
      instance.current.options.theme = getTheme(host.current);
    }
  }, [dark]);

  return (
    <section
      aria-label="Terminal"
      className="bg-muted flex h-full min-h-0 flex-col"
    >
      <div className="border-border/70 bg-surface flex h-8 shrink-0 items-center gap-2 border-b px-3">
        <TerminalIcon className="text-accent-foreground size-3.5 shrink-0" />
        <h3 className="text-xs font-medium">Terminal</h3>
        {status ? (
          <span
            className="text-muted-foreground min-w-0 truncate text-xs"
            role="status"
            title={status}
          >
            {status}
          </span>
        ) : null}
        {ended ? (
          <Button
            className="ml-auto"
            size="icon-xs"
            variant="ghost"
            title="Restart terminal"
            aria-label="Restart terminal"
            onClick={onRestart}
          >
            <RotateCwIcon />
          </Button>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-hidden px-2.5 py-2">
        <div className="h-full w-full" data-terminal-input ref={host} />
      </div>
    </section>
  );
}

export default function TerminalPanel({
  cwd,
  dark,
}: {
  cwd: string;
  dark: boolean;
}): React.JSX.Element {
  const [attempt, setAttempt] = useState(0);
  return (
    <TerminalSession
      key={attempt}
      cwd={cwd}
      dark={dark}
      onRestart={() => {
        setAttempt((current) => current + 1);
      }}
    />
  );
}
