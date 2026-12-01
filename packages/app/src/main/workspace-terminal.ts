import {
  execFile,
  spawn,
  type ChildProcessWithoutNullStreams,
} from "node:child_process";
import { isAbsolute } from "node:path";

import type { TerminalEvent, TerminalSize } from "@shared/ipc-types";
import { ipcMain, type IpcMainEvent, type IpcMainInvokeEvent } from "electron";

const mac = process.platform === "darwin";
const terminalDevice = /^\/dev\/(?:ttys[\da-z]+|pts\/\d+)$/u;

const expectProgram = `
log_user 0
set stty_init "rows $env(YUKINO_TERM_ROWS) columns $env(YUKINO_TERM_COLS)"
spawn -noecho $env(YUKINO_TERM_SHELL) -i
puts $spawn_out(slave,name)
flush stdout
set pty [exp_open -leaveopen]
fconfigure $pty -translation binary -blocking 0 -buffering none
fconfigure stdin -translation binary -blocking 0
fconfigure stdout -translation binary -buffering none
fileevent stdin readable {
  set data [read stdin 4096]
  if {[eof stdin] || [catch {puts -nonewline $pty $data}]} { exit }
}
fileevent $pty readable {
  if {[catch {read $pty 4096} data] || [eof $pty]} {
    set result [wait]
    exit [lindex $result 3]
  }
  puts -nonewline stdout $data
}
vwait forever
`;

function startShell(
  cwd: string,
  size: TerminalSize,
): ChildProcessWithoutNullStreams {
  if (!mac && process.platform !== "linux") {
    throw new Error("The integrated terminal is available on macOS and Linux.");
  }

  const preferredShell = process.env.SHELL;
  const shell =
    preferredShell && isAbsolute(preferredShell)
      ? preferredShell
      : mac
        ? "/bin/zsh"
        : "/bin/sh";
  const env = {
    ...process.env,
    TERM: "xterm-256color",
    COLORTERM: "truecolor",
    SHELL: shell,
    YUKINO_TERM_SHELL: shell,
    YUKINO_TERM_ROWS: String(size.rows),
    YUKINO_TERM_COLS: String(size.cols),
  };

  // Expect can allocate a PTY on macOS when Electron has no controlling terminal.
  return mac
    ? spawn("/usr/bin/expect", ["-N", "-n", "-c", expectProgram], { cwd, env })
    : spawn(
        "/usr/bin/script",
        [
          "-qefc",
          '/bin/stty rows "$YUKINO_TERM_ROWS" cols "$YUKINO_TERM_COLS"; /usr/bin/tty; export SHELL="$YUKINO_TERM_SHELL"; exec "$SHELL" -i',
          "/dev/null",
        ],
        { cwd, env: { ...env, SHELL: "/bin/sh" } },
      );
}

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
    if (!terminal.device || terminal.resize) {
      return;
    }
    terminal.resize = execFile(
      "/bin/stty",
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

  register(getCwd: () => string | undefined): void {
    ipcMain.handle(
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
          throw new Error("Open a terminal in the current project.");
        }
        this.stop();
        const child = startShell(current, size);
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
        let initial = "";
        child.stdout.setEncoding("utf8").on("data", (text: string) => {
          if (!terminal.device) {
            initial += text;
            const end = initial.indexOf("\n");
            if (end < 0 && initial.length < 256) {
              return;
            }
            const device = initial.slice(0, end).trim();
            if (!terminalDevice.test(device)) {
              send({
                type: "error",
                message: "Could not initialize the terminal device.",
              });
              this.stop();
              return;
            }
            terminal.device = device;
            if (terminal.size !== size) {
              this.resize(terminal, terminal.size);
            }
            send({ type: "ready" });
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

    ipcMain.on("terminal:close", (event, id: unknown) => {
      if (this.matches(event, id)) {
        this.stop();
      }
    });
    ipcMain.on("terminal:ack", (event, id: unknown) => {
      const terminal = this.matches(event, id);
      terminal?.process.stdout.resume();
      terminal?.process.stderr.resume();
    });
    ipcMain.on("terminal:input", (event, id: unknown, data: unknown) => {
      const terminal = this.matches(event, id);
      if (
        terminal?.device &&
        typeof data === "string" &&
        data.length <= 1_048_576 &&
        terminal.process.stdin.writableLength < 1_048_576
      ) {
        terminal.process.stdin.write(data);
      }
    });
    ipcMain.on("terminal:resize", (event, id: unknown, dimensions: unknown) => {
      const terminal = this.matches(event, id);
      const size = readSize(dimensions);
      if (terminal && size) {
        this.resize(terminal, size);
      }
    });
  }
}
