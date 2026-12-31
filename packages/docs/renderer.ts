import { readFile } from "node:fs/promises";
const bundle = "./dist-ssr/entry-server.js";
export const {
  base,
  render,
}: { base: string; render: (html: string) => string } = await import(bundle);
export const template = await readFile(
  new URL("./dist-ssr/index.html", import.meta.url),
  "utf8",
);
