import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";

import { terminalCommand } from "@main/terminal-command.ts";
import { test } from "vitest";

const size = { rows: 25, cols: 80 };

test("uses resolved PTY tools on Linux and macOS", () => {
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

test.skipIf(process.platform === "win32")(
  "frames the PTY name on its own line with or without a newline from tty",
  () => {
    const { args, env } = terminalCommand(
      size,
      "linux",
      { SHELL: "/bin/echo" },
      (name) => name,
    );
    for (const device of ["/dev/pts/12", "/dev/pts/12\n"]) {
      const output = execFileSync(
        "/bin/sh",
        [
          "-c",
          `
        stty() { :; }
        tty() { printf '%s' "$DEVICE"; }
        ${args[1]}
      `,
        ],
        { env: { ...env, DEVICE: device }, encoding: "utf8" },
      );
      assert.equal(output, "/dev/pts/12\n-i\n");
    }
  },
);

test("provides line input without PTY tools or native addons", () => {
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
