import { copyFile, writeFile } from "node:fs/promises";
await copyFile("dist/index.html", "dist-ssr/index.html");
const { render, template } = await import("./renderer.ts");
await writeFile("dist/index.html", render(template));
