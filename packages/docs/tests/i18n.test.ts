import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { buildReference } from "../reference.ts";
import { i18n } from "../src/lib/i18n.ts";
import en from "../src/locales/en.json" with { type: "json" };

test("English messages are nonempty and use valid i18next placeholders", () => {
  function check(value: unknown, path = "") {
    if (typeof value === "string") {
      assert.ok(value.trim(), path);
      assert.doesNotMatch(value.replaceAll(/\{\{\w+\}\}/gu, ""), /[{}]/u, path);
      return;
    }
    assert.ok(
      value && typeof value === "object" && !Array.isArray(value),
      path,
    );
    for (const [key, child] of Object.entries(value)) {
      check(child, path ? `${path}.${key}` : key);
    }
  }
  check(en);
});

test("English labels preserve interpolation values", () => {
  assert.equal(i18n.t("showcase.statusModel", { model: "A&B" }), "model A&B");
  assert.equal(
    i18n.t("agents.team.members", { count: 4 }),
    "4 members · in-process",
  );
});

test("the CLI README renders unique reference anchors and valid local links", () => {
  const readme = readFileSync(
    new URL("../../yukino/README.md", import.meta.url),
    "utf8",
  );
  const chapters = buildReference(readme);
  assert.ok(chapters.length > 0);
  const html = chapters.map(({ html }) => html).join("");
  const ids = Array.from(html.matchAll(/ id="(ref-[^"]+)"/gu), ([, id]) => id);
  assert.equal(ids.length, new Set(ids).size);
  for (const chapter of chapters) {
    for (const { id } of [chapter, ...chapter.topics])
      assert.ok(ids.includes(id), id);
  }
  for (const [, id] of html.matchAll(/ href="#([^"]+)"/gu))
    assert.ok(ids.includes(id), id);
});

test("the reference rejects duplicate headings and unknown links", () => {
  assert.throws(
    () => buildReference("## Setup\n## Setup\n"),
    /Duplicate reference heading/u,
  );
  assert.throws(
    () => buildReference("## Setup\n[Missing](#missing)"),
    /Unknown reference heading/u,
  );
});
