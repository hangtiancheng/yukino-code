import {
  execFile,
  spawn,
  type ChildProcessWithoutNullStreams,
} from "node:child_process";

import { terminalCommand } from "@main/terminal-command";
import { i18n } from "@shared/i18n";
import type { TerminalEvent, TerminalSize } from "@shared/ipc-types";
import type { WebContents, IpcMainEvent, IpcMainInvokeEvent } from "electron";

const mac = process.platform === "darwin";
const terminalDevice = /^\/dev\/(?:ttys[\da-z]+|pts\/\d+)$/u;

function readSize(value: unknown): TerminalSize | undefined {
  if (
    !value ||
    typeof value !== "object" ||
    !("cols" in value) ||
    !("rows" in value)
  ) {
    return undefined;
  }
  const { cols, rows } = value;
  if (
    typeof cols === "number" &&
    typeof rows === "number" &&
    Number.isInteger(cols) &&
    Number.isInteger(rows) &&
    cols >= 2 &&
    cols <= 1000 &&
    rows >= 1 &&
    rows <= 1000
  ) {
    return { cols, rows };
  }
  return undefined;
}

type TerminalIpc = IpcMainEvent | IpcMainInvokeEvent;

interface TerminalSession {
  owner: TerminalIpc["sender"];
  id: string;
  process: ChildProcessWithoutNullStreams;
  size: TerminalSize;
  device?: string;
  stty?: string;
  resize?: ReturnType<typeof execFile>;
  detach: () => void;
}

export class WorkspaceTerminal {
  private active?: TerminalSession;

  private matches(
    event: TerminalIpc,
    id: unknown,
  ): TerminalSession | undefined {
    const terminal = this.active;
    if (
      terminal &&
      terminal.id === id &&
      terminal.owner === event.sender &&
      event.senderFrame === event.sender.mainFrame
    ) {
      return terminal;
    }
    return undefined;
  }

  stop(): void {
    const terminal = this.active;
    if (!terminal) {
      return;
    }
    this.active = undefined;
    terminal.detach();
    terminal.resize?.kill();
    terminal.process.stdin.destroy();
    terminal.process.stdout.destroy();
    terminal.process.stderr.destroy();
    terminal.process.kill();
  }

  private resize(terminal: TerminalSession, size: TerminalSize): void {
    terminal.size = size;
    if (!terminal.stty || !terminal.device || terminal.resize) {
      return;
    }
    terminal.resize = execFile(
      terminal.stty,
      [
        mac ? "-f" : "-F",
        terminal.device,
        "rows",
        String(size.rows),
        "cols",
        String(size.cols),
      ],
      () => {
        terminal.resize = undefined;
        if (this.active === terminal && terminal.size !== size) {
          this.resize(terminal, terminal.size);
        }
      },
    );
  }

  register(ipc: WebContents["ipc"], getCwd: () => string | undefined): void {
    ipc.handle(
      "terminal:open",
      (event, id: unknown, cwd: unknown, dimensions: unknown) => {
        const size = readSize(dimensions);
        const owner = event.sender;
        const current = getCwd();
        if (
          event.senderFrame !== owner.mainFrame ||
          typeof id !== "string" ||
          id.length > 64 ||
          !current ||
          current !== cwd ||
          !size
        ) {
          throw new Error(i18n.t("errors.terminal"));
        }
        this.stop();
        const { command, args, env, stty } = terminalCommand(size);
        const child = spawn(command, args, {
          cwd: current,
          env,
          windowsHide: true,
        });
        const stop = (): void => {
          this.stop();
        };
        const navigate = ({
          isMainFrame,
          isSameDocument,
        }: {
          isMainFrame: boolean;
          isSameDocument: boolean;
        }): void => {
          if (isMainFrame && !isSameDocument) {
            stop();
          }
        };
        const terminal: TerminalSession = {
          owner,
          id,
          process: child,
          stty,
          size,
          detach: () => {
            owner.off("destroyed", stop);
            owner.off("render-process-gone", stop);
            owner.off("did-start-navigation", navigate);
          },
        };
        this.active = terminal;
        owner.on("destroyed", stop);
        owner.on("render-process-gone", stop);
        owner.on("did-start-navigation", navigate);

        const send = (message: TerminalEvent): void => {
          if (this.active === terminal && !owner.isDestroyed()) {
            owner.send("terminal:event", id, message);
          }
        };
        const output = (text: string): void => {
          if (text) {
            child.stdout.pause();
            child.stderr.pause();
            send({ type: "output", text });
          }
        };
        if (!stty) {
          child.once("spawn", () => {
            send({ type: "ready", mode: "line" });
          });
        }
        let initial = "";
        child.stdout.setEncoding("utf8").on("data", (text: string) => {
          if (stty && !terminal.device) {
            initial += text;
            const end = initial.indexOf("\n");
            if (end < 0 && initial.length < 256) {
              return;
            }
            const device = initial.slice(0, end).trim();
            if (end < 0 || !terminalDevice.test(device)) {
              send({
                type: "error",
                message: i18n.t("errors.terminalDevice"),
              });
              this.stop();
              return;
            }
            terminal.device = device;
            if (terminal.size !== size) {
              this.resize(terminal, terminal.size);
            }
            send({ type: "ready", mode: "pty" });
            text = initial.slice(end + 1);
            initial = "";
          }
          output(text);
        });
        child.stderr.setEncoding("utf8").on("data", output);
        // Closing the PTY can race with the last keystroke.
        child.stdin.on("error", () => undefined);
        child.on("error", (error) => {
          send({ type: "error", message: error.message });
          if (this.active === terminal) {
            this.stop();
          }
        });
        child.on("close", (code, signal) => {
          send({ type: "exit", code, signal });
          if (this.active === terminal) {
            this.stop();
          }
        });
      },
    );

    ipc.on("terminal:close", (event, id: unknown) => {
      if (this.matches(event, id)) {
        this.stop();
      }
    });
    ipc.on("terminal:ack", (event, id: unknown) => {
      const terminal = this.matches(event, id);
      terminal?.process.stdout.resume();
      terminal?.process.stderr.resume();
    });
    ipc.on("terminal:input", (event, id: unknown, data: unknown) => {
      const terminal = this.matches(event, id);
      if (
        terminal &&
        (!terminal.stty || terminal.device) &&
        typeof data === "string" &&
        data.length <= 1_048_576 &&
        terminal.process.stdin.writableLength < 1_048_576
      ) {
        terminal.process.stdin.write(data);
      }
    });
    ipc.on("terminal:resize", (event, id: unknown, dimensions: unknown) => {
      const terminal = this.matches(event, id);
      const size = readSize(dimensions);
      if (terminal && size) {
        this.resize(terminal, size);
      }
    });
  }
}
