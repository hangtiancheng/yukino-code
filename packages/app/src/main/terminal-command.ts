import { isAbsolute, win32 } from "node:path";

import type { TerminalSize } from "@shared/ipc-types";
import { whichCommandSync } from "which-command";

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

// The PTY reader needs exactly one line even when tty omits the newline.
const scriptProgram = String.raw`
"$YUKINO_STTY" rows "$YUKINO_TERM_ROWS" cols "$YUKINO_TERM_COLS" || exit 1
device=$("$YUKINO_TTY") || exit 1
printf '%s\n' "$device"
export SHELL="$YUKINO_TERM_SHELL"
exec "$SHELL" -i
`;

interface ShellCommand {
  command: string;
  args: string[];
  env: NodeJS.ProcessEnv;
  stty?: string;
}

export function terminalCommand(
  size: TerminalSize,
  platform: NodeJS.Platform = process.platform,
  env: NodeJS.ProcessEnv = process.env,
  find: (command: string) => string | undefined = whichCommandSync,
): ShellCommand {
  if (platform === "win32") {
    const command = win32.join(
      env.SystemRoot ?? "C:\\Windows",
      "System32",
      "cmd.exe",
    );
    return { command, args: ["/d", "/q", "/k", "chcp 65001>nul"], env };
  }
  const mac = platform === "darwin";
  const shell =
    (env.SHELL && isAbsolute(env.SHELL) && find(env.SHELL)) ||
    (mac ? "/bin/zsh" : "/bin/sh");
  const stty = find("stty");
  const host = find(mac ? "expect" : "script");
  const tty = mac ? undefined : find("tty");
  if (!host || !stty || (!mac && !tty)) {
    return {
      command: shell,
      args: ["-i"],
      env: { ...env, SHELL: shell, TERM: "dumb" },
    };
  }
  const terminalEnv = {
    ...env,
    TERM: "xterm-256color",
    COLORTERM: "truecolor",
    SHELL: mac ? shell : "/bin/sh",
    YUKINO_TERM_SHELL: shell,
    YUKINO_TERM_ROWS: String(size.rows),
    YUKINO_TERM_COLS: String(size.cols),
    YUKINO_STTY: stty,
    YUKINO_TTY: tty,
  };
  return {
    command: host,
    stty,
    env: terminalEnv,
    args: mac
      ? ["-N", "-n", "-c", expectProgram]
      : ["-qefc", scriptProgram, "/dev/null"],
  };
}
