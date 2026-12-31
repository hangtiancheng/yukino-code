import { expect, it } from "vitest";
import { highlight, languageFor } from "~/lib/syntax";

it.each([
  ["main.go", "package main\nfunc main() {}"],
  ["file.tsx", "const value = <View />;"],
  ["example.py", "def run():\n    return 42"],
  ["sh", "echo 'hello'"],
  ["file.yaml", "name: 'test'"],
  ["diff", "+ added\n- removed"],
])("colors %s without altering the text", (path, text) => {
  const spans = highlight(text, path, false);
  expect(spans.map((span) => span.text).join("")).toEqual(text);
  expect(spans.some((span) => span.color)).toBe(true);
});
it("renders unknown languages and very large files as plain text", () => {
  expect(languageFor("a.constructor")).toBe("text");
  expect(highlight("const a = 1;".repeat(10000), "file.js", true)).toHaveLength(
    1,
  );
});

it("distinguishes additions and deletions in both color schemes", () => {
  const text = "+ added\n- removed";
  const light = highlight(text, "diff", false);
  const dark = highlight(text, "diff", true);
  for (const spans of [light, dark]) {
    expect(spans.map((s) => s.text).join("")).toBe(text);
    expect(new Set(spans.map((s) => s.color).filter(Boolean)).size).toBe(2);
  }
  expect(light.map((s) => s.color)).not.toEqual(dark.map((s) => s.color));
});
