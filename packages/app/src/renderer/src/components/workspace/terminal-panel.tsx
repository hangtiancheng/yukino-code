import "@xterm/xterm/css/xterm.css";

import { Button } from "@renderer/components/ui/button";
import type { TerminalEvent } from "@shared/ipc-types";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal, type ITheme } from "@xterm/xterm";
import { RotateCwIcon, TerminalIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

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
  const { t } = useTranslation();

  const host = useRef<HTMLDivElement>(null);
  const instance = useRef<Terminal>(null);
  const [state, setState] =
    useState<Exclude<TerminalEvent, { type: "output" }>>();
  const lineMode = state?.type === "ready" && state.mode === "line";
  const ended = state?.type === "exit" || state?.type === "error";
  const status = !state
    ? t("terminal.starting")
    : state.type === "error"
      ? state.message
      : state.type === "exit"
        ? state.signal
          ? t("terminal.stopped", { signal: state.signal })
          : t("terminal.exited", { code: state.code ?? t("common.unknown") })
        : lineMode
          ? t("terminal.lineMode")
          : null;
  const commandInput = useRef<HTMLInputElement>(null);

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
    const finish = (
      event: Extract<TerminalEvent, { type: "exit" | "error" }>,
    ): void => {
      ready = false;
      terminal.options.disableStdin = true;
      setState(event);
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
          setState(event);
          if (event.mode === "line") {
            terminal.options.convertEol = true;
            terminal.options.disableStdin = true;
            return;
          }
          ready = true;
          if (element.offsetWidth && element.offsetHeight) {
            terminal.focus();
          }
          break;
        case "error":
        case "exit":
          finish(event);
          break;
      }
    });
    const data = terminal.onData((text) => {
      if (ready) {
        window.electronApi.terminalInput(id, text);
      }
    });
    const input = commandInput.current;
    const submit = (event: KeyboardEvent): void => {
      if (!input || event.key !== "Enter" || event.isComposing) {
        return;
      }
      event.preventDefault();
      const command = input.value;
      input.value = "";
      terminal.writeln(command);
      window.electronApi.terminalInput(id, command + "\n");
    };
    input?.addEventListener("keydown", submit);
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
              finish({
                type: "error",
                message: error instanceof Error ? error.message : String(error),
              });
            }
          });
      }
    });
    observer.observe(element);

    return () => {
      disposed = true;
      observer.disconnect();
      unsubscribe();
      input?.removeEventListener("keydown", submit);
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
    if (lineMode) {
      commandInput.current?.focus();
    }
  }, [lineMode]);

  useEffect(() => {
    if (host.current && instance.current) {
      instance.current.options.theme = getTheme(host.current);
    }
  }, [dark]);

  return (
    <section
      aria-label={t("editor.terminal")}
      className="flex h-full min-h-0 flex-col bg-muted"
    >
      <div className="flex h-8 shrink-0 items-center gap-2 border-b border-border/70 bg-surface px-3">
        <TerminalIcon className="size-3.5 shrink-0 text-accent-foreground" />
        <h3 className="text-xs font-medium">{t("editor.terminal")}</h3>
        {status ? (
          <span
            className="min-w-0 truncate text-xs text-muted-foreground"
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
            title={t("terminal.restart")}
            aria-label={t("terminal.restart")}
            onClick={onRestart}
          >
            <RotateCwIcon />
          </Button>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-hidden px-2.5 py-2">
        <div className="h-full w-full" data-terminal-input ref={host} />
      </div>
      <input
        ref={commandInput}
        hidden={!lineMode || ended}
        disabled={!lineMode || ended}
        data-terminal-input
        aria-label={t("terminal.command")}
        placeholder={t("terminal.placeholder")}
        autoComplete="off"
        spellCheck={false}
        className="border-t border-border bg-surface px-3 py-1 font-mono text-xs"
      />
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
      key={JSON.stringify([cwd, attempt])}
      cwd={cwd}
      dark={dark}
      onRestart={() => {
        setAttempt((current) => current + 1);
      }}
    />
  );
}
