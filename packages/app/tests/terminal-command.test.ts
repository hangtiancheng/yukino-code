import assert from "node:assert/strict";
import { test } from "node:test";

import { terminalCommand } from "@main/terminal-command.ts";

const size = { rows: 25, cols: 80 };

void test("uses resolved PTY tools on Linux and macOS", () => {
  const find = (name: string) =>
    name.startsWith("/") ? name : "/nix/profile/bin/" + name;
  const linux = terminalCommand(
    size,
    "linux",
    { SHELL: "/nix/bin/bash" },
    find,
  );
  assert.equal(linux.command, "/nix/profile/bin/script");
  assert.equal(linux.env.YUKINO_STTY, "/nix/profile/bin/stty");
  assert.equal(linux.env.YUKINO_TTY, "/nix/profile/bin/tty");
  assert.equal(linux.env.YUKINO_TERM_SHELL, "/nix/bin/bash");
  assert.equal(linux.env.YUKINO_TERM_COLS, "80");
  assert.equal(
    terminalCommand(size, "darwin", {}, find).command,
    "/nix/profile/bin/expect",
  );
});
void test("provides line input without PTY tools or native addons", () => {
  const missing = () => undefined;
  const linux = terminalCommand(size, "linux", { SHELL: "/missing" }, missing);
  assert.equal(linux.command, "/bin/sh");
  assert.equal(linux.stty, undefined);
  const win = terminalCommand(
    size,
    "win32",
    { SystemRoot: "D:\\Windows" },
    missing,
  );
  assert.equal(win.command, "D:\\Windows\\System32\\cmd.exe");
  assert.equal(win.stty, undefined);
  assert.ok(win.args.includes("/d"));
});
