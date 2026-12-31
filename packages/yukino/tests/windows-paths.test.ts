import type * as nodePath from "node:path";

import { expect, it, vi } from "vitest";

import { relativePathWithin } from "@/utils/paths.js";
import { containsPath } from "@/workflow/paths.js";

vi.mock("node:path", async (importOriginal) => {
  const path = await importOriginal<typeof nodePath>();
  return { ...path, ...path.win32, default: path.win32 };
});

it("accepts drive roots, mixed separators and case differences", () => {
  expect(containsPath("C:/", "C:/project/file")).toBe(true);
  expect(relativePathWithin("C:/Project", "c:\\project\\..notes")).toBe(
    "..notes",
  );
  expect(relativePathWithin("C:/Project", "C:/project")).toBe("");
});

it("excludes different drives, sibling prefixes and other UNC shares", () => {
  expect(containsPath("C:/project", "D:/project/file")).toBe(false);
  expect(containsPath("C:/project", "C:/project-old")).toBe(false);
  expect(containsPath("//host/share/", "//host/share/file")).toBe(true);
  expect(containsPath("//host/share/", "//host/other/file")).toBe(false);
});
