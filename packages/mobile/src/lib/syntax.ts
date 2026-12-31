import Prism from "prismjs";
import "prismjs/components/prism-typescript";
import "prismjs/components/prism-jsx";
import "prismjs/components/prism-tsx";
import "prismjs/components/prism-json";
import "prismjs/components/prism-bash";
import "prismjs/components/prism-go";
import "prismjs/components/prism-python";
import "prismjs/components/prism-yaml";
import "prismjs/components/prism-markdown";
import "prismjs/components/prism-diff";
import "prismjs/components/prism-rust";
import "prismjs/components/prism-java";
import "prismjs/components/prism-kotlin";
import "prismjs/components/prism-swift";
import "prismjs/components/prism-sql";

const languages = new Map(
  Object.entries({
    js: "javascript",
    mjs: "javascript",
    cjs: "javascript",
    ts: "typescript",
    mts: "typescript",
    cts: "typescript",
    py: "python",
    sh: "bash",
    zsh: "bash",
    shell: "bash",
    yml: "yaml",
    md: "markdown",
    kt: "kotlin",
    rs: "rust",
    jsonc: "json",
    patch: "diff",
  }),
);

export function languageFor(path: string) {
  const extension = path.toLowerCase().split(".").at(-1) ?? "";
  const language = languages.get(extension) ?? extension;
  return Object.hasOwn(Prism.languages, language) &&
    typeof Prism.languages[language] === "object"
    ? language
    : "text";
}

const colors = new Map(
  Object.entries({
    comment: ["#586a80", "#a5b4c8"],
    prolog: ["#586a80", "#a5b4c8"],
    property: ["#036789", "#7dd3fc"],
    keyword: ["#6d28d9", "#c4b5fd"],
    builtin: ["#0e6771", "#67e8f9"],
    boolean: ["#a1430a", "#fdba74"],
    number: ["#a1430a", "#fdba74"],
    string: ["#087442", "#86efac"],
    "attr-value": ["#087442", "#86efac"],
    "attr-name": ["#036789", "#7dd3fc"],
    operator: ["#1d4ed8", "#93c5fd"],
    function: ["#914a07", "#fde68a"],
    "class-name": ["#0e6771", "#67e8f9"],
    tag: ["#b42338", "#fda4af"],
    deleted: ["#b42338", "#fda4af"],
    inserted: ["#087442", "#86efac"],
    regex: ["#a21b68", "#f9a8d4"],
  }),
);

export function highlight(text: string, path: string, dark: boolean) {
  const colorFor = (type: string) => colors.get(type)?.[dark ? 1 : 0];
  const language = languageFor(path);
  const spans: { text: string; color?: string }[] = [];
  function visit(token: Prism.TokenStream, color?: string) {
    if (typeof token === "string") {
      const last = spans.at(-1);
      if (last && last.color === color) last.text += token;
      else spans.push({ text: token, color });
    } else if (Array.isArray(token)) {
      for (const part of token) visit(part, color);
    } else {
      const alias = Array.isArray(token.alias) ? token.alias[0] : token.alias;
      visit(
        token.content,
        colorFor(token.type) ?? (alias && colorFor(alias)) ?? color,
      );
    }
  }
  if (language !== "text" && text.length <= 40000) {
    try {
      visit(Prism.tokenize(text, Prism.languages[language]));
      if (spans.length <= 2500) return spans;
    } catch {
      // Deeply nested input can exceed Prism's recursion limit.
    }
  }
  return [{ text, color: undefined }];
}
