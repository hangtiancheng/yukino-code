import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { once } from "node:events";
import { test } from "node:test";
import en from "../src/locales/en.json" with { type: "json" };
import { base } from "../renderer.ts";
import { server } from "../server.ts";

test("static and request rendering deliver the complete site under the configured base", async (context) => {
  server.listen(0, "127.0.0.1");
  context.after(() => server.close());
  await once(server, "listening");
  const address = server.address();
  assert.ok(address && typeof address === "object");
  const origin = "http://127.0.0.1:" + address.port;
  const response = await fetch(origin + base);
  assert.equal(response.status, 200);
  const html = await response.text();
  const file = await readFile(
    new URL("../dist/index.html", import.meta.url),
    "utf8",
  );
  assert.ok(html === file, "Request HTML differs from the static build");
  assert.doesNotMatch(html, /__DOCS_|<!--app-->/);
  for (const id of [
    "top",
    "terminal-demo",
    "install",
    "reference",
    "ref-first-session",
    "ref-images-and-screenshots",
  ]) {
    assert.ok(html.includes('id="' + id + '"'), id);
  }
  assert.ok(html.includes(`<title>${en.meta.title}</title>`));
  assert.ok(html.includes(`aria-label="${en.showcase.tablistAria}"`));
  for (const label of [
    en.showcase.tabTerminal,
    en.showcase.tabBrowser,
    en.showcase.tabPrint,
  ]) {
    assert.ok(html.includes(label), label);
  }
  assert.equal(html.match(/role="tab"/g)?.length, 3);
  assert.equal(html.match(/role="tabpanel"/g)?.length, 1);
  assert.match(html, /<details name="faq"/);
  assert.match(html, /go install github.com/);
  assert.match(html, /npm i -g @yukino.js\/yukino/);
  const scripts = Array.from(html.matchAll(/<script [^>]*src="([^"]+)"/g));
  assert.equal(scripts.length, 1);
  const src = scripts[0][1];
  assert.ok(src.startsWith(base + "assets/"));
  const entry = await fetch(origin + src);
  assert.equal(entry.status, 200);
  const script = await entry.text();
  assert.match(script, /import\(["'`].*hydrate-.*\.js["'`]\)/);
  assert.doesNotMatch(script, /ref-first-session|react-dom\/client/);
  assert.equal((await fetch(origin + base + "missing")).status, 404);
});
