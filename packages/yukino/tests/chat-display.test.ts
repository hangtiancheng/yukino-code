import { readFileSync } from "node:fs";

import { expect, it } from "vitest";
import { z } from "zod";

import {
  displayMessage,
  hasMessageText,
  withoutInternalBlocks,
} from "@/utils/chat-display.js";

const fixture = new URL(
  "../../../apps/yukino/utils/testdata/chat_display.json",
  import.meta.url,
);
const cases = z
  .array(z.object({ name: z.string(), text: z.string(), visible: z.string() }))
  .parse(JSON.parse(readFileSync(fixture, "utf8")));

it.each(cases)("$name", ({ text, visible }) => {
  expect(displayMessage(text)).toBe(visible);
  expect(displayMessage(visible)).toBe(visible);
});

it("keeps whitespace in live text and rejects an invisible draft", () => {
  expect(withoutInternalBlocks("  Answer\n<system-reminder>hidden")).toBe(
    "  Answer\n",
  );
  expect(hasMessageText("\u200B \t\u2060")).toBe(false);
  expect(hasMessageText("👩‍💻")).toBe(true);
});
