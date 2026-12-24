import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { Lexer, Marked, Renderer, type Token, type Tokens } from "marked";
import type { Plugin } from "vite";

const moduleId = "virtual:yukino-reference";
const omitted = new Set(["ref-overview", "ref-terminal-rendering-tests"]);

function anchor(title: string) {
  return `ref-${title
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s+/gu, "-")}`;
}

const escapeHtml = (text: string) =>
  text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

function headings(tokens: Token[]) {
  return tokens.filter(
    (token): token is Tokens.Heading =>
      token.type === "heading" && token.depth >= 2,
  );
}

export function buildReference(source: string) {
  const renderer = new Renderer();
  const tokens = Lexer.lex(source);
  const ids = new Set<string>();
  for (const { text } of headings(tokens)) {
    const id = anchor(text);
    if (ids.has(id)) throw new Error(`Duplicate reference heading: ${text}`);
    ids.add(id);
  }

  function referenceId(title: string) {
    const id = anchor(title);
    if (!ids.has(id)) throw new Error(`Unknown reference heading: ${title}`);
    return id;
  }

  renderer.heading = function ({ text, depth, tokens }) {
    const level = Math.min(depth + 1, 6);
    return `<h${level} id="${referenceId(text)}">${this.parser.parseInline(tokens)}</h${level}>\n`;
  };
  renderer.html = ({ text }) => escapeHtml(text);
  renderer.link = function (token) {
    const href = token.href.startsWith("#")
      ? `#${referenceId(decodeURIComponent(token.href.slice(1)))}`
      : new URL(
          token.href,
          "https://github.com/hangtiancheng/yukino-code/blob/main/packages/yukino/README.md",
        ).href;
    if (!/^(?:#|https?:)/u.test(href))
      return this.parser.parseInline(token.tokens);
    return Renderer.prototype.link.call(this, { ...token, href });
  };

  const markdown = new Marked({ renderer });
  const sections: { id: string; title: string; tokens: Token[] }[] = [];
  for (const token of tokens) {
    if (token.type === "heading" && token.depth === 2) {
      sections.push({
        id: referenceId(token.text),
        title: token.text,
        tokens: [],
      });
    }
    sections.at(-1)?.tokens.push(token);
  }
  return sections
    .filter(({ id }) => !omitted.has(id))
    .map(({ id, title, tokens }) => ({
      id,
      title,
      topics: headings(tokens)
        .filter(({ depth }) => depth === 3)
        .map(({ text }) => ({ id: referenceId(text), title: text })),
      html: markdown.parser(tokens),
    }));
}

export function yukinoReference(): Plugin {
  return {
    name: "yukino-reference",
    resolveId(id) {
      if (id === moduleId) return `\0${id}`;
    },
    load(id) {
      if (id !== `\0${moduleId}`) return;
      const path = fileURLToPath(
        new URL("../yukino/README.md", import.meta.url),
      );
      this.addWatchFile(path);
      const chapters = buildReference(readFileSync(path, "utf8"));
      return `export default ${JSON.stringify(chapters)};`;
    },
  };
}
