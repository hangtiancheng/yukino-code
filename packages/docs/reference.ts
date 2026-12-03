import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { Marked, Renderer, type Token, type Tokens } from "marked";
import type { Plugin } from "vite";

const MODULE_ID = "virtual:yukino-reference";
const README_URL =
  "https://github.com/hangtiancheng/yukino-code/blob/main/packages/yukino/README.md";
const readmePath = fileURLToPath(
  new URL("../yukino/README.md", import.meta.url),
);
const omitted = new Set(["Overview", "Terminal Rendering Tests"]);

function anchor(title: string) {
  return `ref-${title
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s+/gu, "-")}`;
}

const escapeHtml = (text: string) =>
  text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

export function yukinoReference(): Plugin {
  return {
    name: "yukino-reference",
    resolveId(id) {
      if (id === MODULE_ID) return `\0${id}`;
    },
    load(id) {
      if (id !== `\0${MODULE_ID}`) return;
      const seen = new Set<string>();
      const renderer = new Renderer();
      renderer.heading = function ({ text, depth, tokens }) {
        const id = anchor(text);
        if (seen.has(id))
          throw new Error(`Duplicate reference heading: ${text}`);
        seen.add(id);
        const level = Math.min(depth + 1, 6);
        return `<h${level} id="${id}">${this.parser.parseInline(tokens)}</h${level}>\n`;
      };
      renderer.html = ({ text }) => escapeHtml(text);
      renderer.link = function (token) {
        const href = token.href.startsWith("#")
          ? `#ref-${token.href.slice(1)}`
          : new URL(token.href, README_URL).href;
        if (!/^(?:#|https?:)/u.test(href))
          return this.parser.parseInline(token.tokens);
        return Renderer.prototype.link.call(this, { ...token, href });
      };

      const markdown = new Marked({ renderer });
      this.addWatchFile(readmePath);
      const sections: { title: string; tokens: Token[] }[] = [];
      for (const token of markdown.lexer(readFileSync(readmePath, "utf8"))) {
        if (token.type === "heading" && token.depth === 2) {
          sections.push({ title: token.text, tokens: [] });
        }
        sections.at(-1)?.tokens.push(token);
      }
      const chapters = sections
        .filter(({ title }) => !omitted.has(title))
        .map(({ title, tokens }) => ({
          id: anchor(title),
          title,
          topics: tokens
            .filter(
              (token): token is Tokens.Heading =>
                token.type === "heading" && token.depth === 3,
            )
            .map(({ text }) => ({ id: anchor(text), title: text })),
          html: markdown.parser(tokens),
        }));

      return `export default ${JSON.stringify(chapters)};`;
    },
  };
}
