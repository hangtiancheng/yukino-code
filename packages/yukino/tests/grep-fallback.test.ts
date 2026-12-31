import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { PermissionChecker } from "@/permissions/index.js";
import { OPERATION_INTERRUPTED_ERROR } from "@/tools/constants.js";
import { createGrepSearch } from "@/tools/grep-backends.js";
import { GrepTool } from "@/tools/grep.js";
import { SearchOutput } from "@/tools/search-output.js";

let root: string;
let cwd: string;
let bundledRgPath: string | undefined;
const grep = new GrepTool();

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "yukino-grep-"));
  cwd = join(root, "project");
  mkdirSync(cwd);
  writeFileSync(join(cwd, "sample.txt"), "ignored\nNeedle: item\r\n");
  vi.stubEnv("PATH", "");
  bundledRgPath = undefined;
  vi.doMock("@vscode/ripgrep", () => {
    if (!bundledRgPath) {
      throw new Error("Missing optional platform package");
    }
    return { rgPath: bundledRgPath };
  });
});
afterEach(() => {
  vi.doUnmock("@vscode/ripgrep");
  vi.unstubAllEnvs();
  rmSync(root, { recursive: true, force: true });
});

describe("JavaScript Grep", () => {
  it("keeps file admission, binary suppression and Unicode matching", async () => {
    const denied = join(cwd, "private.txt");
    writeFileSync(denied, "变量１２３");
    writeFileSync(join(cwd, "binary.txt"), "变量１２３\n\0");
    writeFileSync(join(cwd, ".hidden.txt"), "note\n变量１２３\n");
    writeFileSync(join(cwd, "ignored.md"), "变量１２３");
    const checker = new PermissionChecker(cwd);
    vi.spyOn(checker, "canReadSearchPath").mockImplementation(
      (file) => file !== denied,
    );
    const result = await grep.execute(
      { cwd, permissionChecker: checker },
      {
        pattern: String.raw`\b\w+\d{3}$`,
        include: "*.txt",
      },
    );
    expect(result).toEqual({
      isError: false,
      output: ".hidden.txt:2:变量１２３",
    });
  });

  it.each([
    "(unclosed",
    "(?=x)",
    String.raw`(x)\1`,
    "foo{",
    "a{,2}",
    String.raw`\n`,
    String.raw`\x00`,
    String.raw`\x{a}`,
    "\n",
  ])("rejects %s even without eligible files", async (pattern) => {
    const result = await grep.execute(
      { cwd },
      { pattern, include: "*.absent" },
    );
    expect(result.isError).toBe(true);
    expect(result.output).toContain("regex parse error");
  });

  it("rejects malformed patterns even with a matching literal, and accepts escaped syntax", async () => {
    writeFileSync(join(cwd, "literal"), "foo{\\n");
    for (const pattern of ["foo{", String.raw`\n`]) {
      expect((await grep.execute({ cwd }, { pattern })).isError).toBe(true);
    }
    for (const pattern of [String.raw`foo\{\\n`, "foo[{]", "fo{2}"]) {
      expect((await grep.execute({ cwd }, { pattern })).output).toContain(
        "literal:1:",
      );
    }
  });

  it("treats options as patterns and preserves colons in CRLF lines", async () => {
    writeFileSync(join(cwd, "options.txt"), "--help: text\r\n");
    const result = await grep.execute(
      { cwd },
      { pattern: "--help", path: "options.txt", include: "*.md" },
    );
    expect(result.output).toBe("options.txt:1:--help: text");
  });

  it("enforces both output limits and avoids catastrophic backtracking", async () => {
    writeFileSync(
      join(cwd, "many.txt"),
      "a".repeat(64) + "!\n" + "a\n".repeat(501),
    );
    const result = await grep.execute(
      { cwd },
      { pattern: "(a+)+$", path: "many.txt" },
    );
    expect(result.output).toContain("many.txt:2:a");
    expect(result.output).toContain("truncated at 500 matches");
    writeFileSync(join(cwd, "many.txt"), ("字".repeat(700) + "\n").repeat(30));
    const large = await grep.execute(
      { cwd },
      { pattern: "字", path: "many.txt" },
    );
    expect(large.output).toContain("truncated at 50KB");
    expect(large.output).toContain("shortened to 2000 bytes");
    expect(large.output).not.toContain("�");
  });

  it("stops after one overflow match for the remaining budget across batches", async () => {
    const search = createGrepSearch({ cwd }, "needle");
    const files = Array.from({ length: 5 }, (_, i) => {
      const file = join(cwd, `f${i}`);
      writeFileSync(file, "needle");
      return file;
    });
    for (const output of [new SearchOutput(2), new SearchOutput(500)]) {
      const byCount = output.remaining.maxMatches === 2;
      const first = byCount
        ? "first"
        : "a".repeat(
            output.remaining.maxBytes - 1 - Buffer.byteLength("f0:1:needle"),
          );
      expect(output.append(first)).toBe(true);
      const matches = await search(files, output.remaining);
      expect(matches.map((m) => m.text)).toEqual([
        "f0:1:needle",
        "f1:1:needle",
      ]);
      for (const match of matches) {
        output.append(match.text);
      }
      expect(output.limit).toBe(byCount ? "matches" : "bytes");
    }
  });

  it("cancels an active search and can run the next request", async () => {
    const controller = new AbortController();
    const pending = grep.execute(
      { cwd, abortSignal: controller.signal },
      { pattern: "needle" },
    );
    setTimeout(() => {
      controller.abort();
    }, 10);
    expect(await pending).toEqual({
      isError: true,
      output: OPERATION_INTERRUPTED_ERROR,
    });
    expect((await grep.execute({ cwd }, { pattern: "needle" })).output).toBe(
      "sample.txt:2:Needle: item",
    );
  });
});

describe.skipIf(process.platform === "win32")("ripgrep selection", () => {
  function install(dir: string, script: string) {
    const path = join(dir, "rg");
    writeFileSync(path, `#!/bin/sh\n${script}\n`, { mode: 0o755 });
    return path;
  }

  it("keeps the bundled binary ahead of PATH", async () => {
    bundledRgPath = install(cwd, `echo '{"type":"summary"}'; exit 1`);
    vi.stubEnv("PATH", root);
    install(root, "echo called > called");
    const result = await grep.execute({ cwd }, { pattern: "needle" });
    expect(result.output).toBe("No matches found.");
    expect(existsSync(join(cwd, "called"))).toBe(false);
  });

  it("does not mistake a loader failure for a successful empty search", async () => {
    vi.stubEnv("PATH", root);
    install(root, "echo 'GLIBC_2.34 not found' >&2; exit 1");
    const result = await grep.execute({ cwd }, { pattern: "needle" });
    expect(result.output).toBe("sample.txt:2:Needle: item");
  });

  it("uses an executable on PATH when the bundled binary cannot spawn", async () => {
    bundledRgPath = join(root, "missing");
    vi.stubEnv("PATH", root);
    install(
      root,
      `echo '{"type":"summary"}'
echo called > called
exit 1`,
    );
    const result = await grep.execute({ cwd }, { pattern: "needle" });
    expect(result.output).toBe("No matches found.");
    expect(existsSync(join(cwd, "called"))).toBe(true);
  });

  it("skips workspace executables and symlinks to them", async () => {
    symlinkSync(install(cwd, "echo called > called"), join(root, "rg"));
    vi.stubEnv("PATH", `.:${cwd}:${root}`);
    const result = await grep.execute(
      { cwd },
      { pattern: "needle", path: "sample.txt" },
    );
    expect(result.output).toBe("sample.txt:2:Needle: item");
    expect(existsSync(join(cwd, "called"))).toBe(false);
  });

  it("discards partial output when rg dies after validation", async () => {
    vi.stubEnv("PATH", root);
    install(
      root,
      `for file do :; done
if [ "$file" = "-" ]; then echo '{"type":"summary"}'; exit 1; fi
echo '{"type":"match","data":{"path":{"text":"sample.txt"},"lines":{"text":"partial"},"line_number":2}}'
echo '{"type":"end","data":{"binary_offset":null}}'
exit 127`,
    );
    const result = await grep.execute({ cwd }, { pattern: "needle" });
    expect(result.output).toBe("sample.txt:2:Needle: item");
  });

  it("stops at the first confirmed byte overflow before a later file fails", async () => {
    vi.stubEnv("PATH", root);
    const match = JSON.stringify({
      type: "match",
      data: {
        path: { text: join(cwd, "sample.txt") },
        lines: { text: "a".repeat(2000) },
        line_number: 1,
      },
    });
    install(
      root,
      `for file do :; done
if [ "$file" = "-" ]; then echo '{"type":"summary"}'; exit 1; fi
i=0
while [ "$i" -lt 26 ]; do
  echo '${match}'
  i=$((i+1))
done
echo '{"type":"end","data":{"binary_offset":null}}'
echo 'later file failed' >&2
exit 2`,
    );
    const result = await grep.execute({ cwd }, { pattern: "a" });
    expect(result.isError).toBe(false);
    expect(result.output).toContain("truncated at 50KB");
  });

  it("keeps native pattern errors without retrying the pattern in JS", async () => {
    vi.stubEnv("PATH", root);
    install(root, 'echo "rg: impossible NUL match: test marker" >&2; exit 2');
    const result = await grep.execute({ cwd }, { pattern: "needle" });
    expect(result.isError).toBe(true);
    expect(result.output).toContain("test marker");
  });
});
