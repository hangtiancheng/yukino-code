import { createServer } from "node:http";
import { fileURLToPath } from "node:url";
import serveStatic from "serve-static";
import { base, render, template } from "./renderer.ts";

const assets = serveStatic(fileURLToPath(new URL("./dist/", import.meta.url)), {
  index: false,
  redirect: false,
});
export const server = createServer((request, response) => {
  const path = request.url?.split("?")[0] ?? "";
  if (request.method !== "GET" && request.method !== "HEAD") {
    response.writeHead(405, { Allow: "GET, HEAD" }).end();
    return;
  }
  if (path === base.slice(0, -1)) {
    response.writeHead(308, { Location: base }).end();
    return;
  }
  if (path === base || path === base + "index.html") {
    try {
      const html = render(template);
      response
        .writeHead(200, { "Content-Type": "text/html; charset=utf-8" })
        .end(html);
    } catch (error) {
      console.error(error);
      response.writeHead(500).end();
    }
    return;
  }
  if (!path.startsWith(base)) {
    response.writeHead(404).end();
    return;
  }
  request.url = path.slice(base.length - 1);
  assets(request, response, () => response.writeHead(404).end());
});
if (import.meta.main) server.listen(Number(process.env.PORT ?? 3000));
