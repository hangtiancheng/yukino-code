import assert from "node:assert/strict";

import { i18n, statusLabel } from "@shared/i18n";
import en from "@shared/locales/en.json";
import { test } from "vitest";

test("only English is registered and unsupported locales use it", () => {
  assert.deepEqual(Object.keys(i18n.store.data), ["en"]);
  assert.equal(i18n.resolvedLanguage, "en");
  assert.equal(i18n.getFixedT("fr")("common.settings"), "Settings");
  const catalog: Record<string, Record<string, string>> = en;
  for (const [section, messages] of Object.entries(catalog)) {
    for (const [key, message] of Object.entries(messages)) {
      assert.ok(message.trim(), `${section}.${key} is empty`);
    }
  }
});

test("counts, dynamic labels and user text are localized safely", () => {
  const t = i18n.getFixedT("en");
  assert.equal(t("queue.messages", { count: 1 }), "1 queued message");
  assert.equal(t("queue.messages", { count: 2 }), "2 queued messages");
  assert.equal(t("editor.closeFile", { path: "A&B.ts" }), "Close A&B.ts");
  assert.equal(statusLabel(t, "in_progress"), "In progress");
  assert.equal(statusLabel(t, "unknown-state"), "unknown-state");
});
