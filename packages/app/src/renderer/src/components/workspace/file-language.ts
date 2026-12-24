import { folderName } from "@renderer/lib/utils";
import type { BundledLanguage } from "shiki";

const languagesByFileName = new Map<string, BundledLanguage>([
  [".env", "dotenv"],
  ["dockerfile", "dockerfile"],
  ["makefile", "makefile"],
]);

const languagesByExtension = new Map<string, BundledLanguage>([
  ["ts", "typescript"],
  ["mts", "typescript"],
  ["cts", "typescript"],
  ["tsx", "tsx"],
  ["js", "javascript"],
  ["mjs", "javascript"],
  ["cjs", "javascript"],
  ["jsx", "jsx"],
  ["json", "json"],
  ["jsonc", "jsonc"],
  ["css", "css"],
  ["scss", "scss"],
  ["html", "html"],
  ["vue", "vue"],
  ["svelte", "svelte"],
  ["md", "markdown"],
  ["mdx", "mdx"],
  ["yml", "yaml"],
  ["yaml", "yaml"],
  ["toml", "toml"],
  ["sh", "shellscript"],
  ["bash", "shellscript"],
  ["zsh", "shellscript"],
  ["py", "python"],
  ["go", "go"],
  ["rs", "rust"],
  ["c", "c"],
  ["h", "c"],
  ["cpp", "cpp"],
  ["hpp", "cpp"],
  ["java", "java"],
  ["kt", "kotlin"],
  ["swift", "swift"],
  ["rb", "ruby"],
  ["php", "php"],
  ["sql", "sql"],
  ["xml", "xml"],
  ["svg", "xml"],
]);

export const fileLanguages = [
  ...new Set([
    ...languagesByFileName.values(),
    ...languagesByExtension.values(),
  ]),
];

export function fileLanguage(path: string): BundledLanguage | undefined {
  const name = folderName(path).toLowerCase();
  const dot = name.lastIndexOf(".");
  return (
    languagesByFileName.get(name) ??
    (dot < 0 ? undefined : languagesByExtension.get(name.slice(dot + 1)))
  );
}
