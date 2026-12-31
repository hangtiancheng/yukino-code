import { once } from "node:events";
import { chmodSync, mkdtempSync, writeFileSync } from "node:fs";
import { createServer, type RequestListener } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, onTestFinished, vi } from "vitest";
import { z } from "zod";

const TextContentSchema = z.object({
  type: z.literal("text"),
  text: z.string(),
});

export function firstText(result: { content: unknown }): string {
  const content = z.array(z.unknown()).parse(result.content);
  return TextContentSchema.parse(content[0]).text;
}

export function makeTempDir(): string {
  return mkdtempSync(path.join(tmpdir(), "yukino-mcp-test-"));
}

export function writeFakeGh(dir: string, script: string): string {
  const gh = path.join(dir, "gh");
  writeFileSync(gh, `#!/bin/sh\n${script}\n`, { encoding: "utf-8" });
  chmodSync(gh, 0o755);
  return gh;
}

export function isolateEnv(keys: string[]): void {
  const saved = new Map<string, string | undefined>();
  beforeEach(() => {
    for (const key of keys) {
      saved.set(key, process.env[key]);
    }
  });
  afterEach(() => {
    for (const [key, value] of saved) {
      if (value === undefined) {
        Reflect.deleteProperty(process.env, key);
      } else {
        process.env[key] = value;
      }
    }
    saved.clear();
    vi.unstubAllGlobals();
  });
}

export async function serveHttp(listener: RequestListener) {
  const server = createServer(listener);
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  onTestFinished(async () => {
    server.closeAllConnections();
    await server[Symbol.asyncDispose]();
  });
  return `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
}

interface RecordedFetch {
  method: string;
  url: string;
  baseUrl: string;
  searchParams: Record<string, string>;
  headers: Record<string, string>;
  body: string | null;
}

export interface FetchRoute {
  method: string;
  url: string;
  status?: number;
  json?: unknown;
  text?: string;
  bytes?: Uint8Array;
  headers?: Record<string, string>;
}

export interface FetchStub {
  calls: RecordedFetch[];
  lastCall(): RecordedFetch;
}

export function stubFetchRoutes(routes: FetchRoute[]): FetchStub {
  const calls: RecordedFetch[] = [];
  const fetchStub = async (
    input: string | URL | Request,
    init?: RequestInit,
  ): Promise<Response> => {
    const url =
      typeof input === "string"
        ? input
        : input instanceof URL
          ? input.href
          : input.url;
    const parsed = new URL(url);
    const headers = new Headers(init?.headers);
    const rawBody = init?.body;
    const recorded: RecordedFetch = {
      method: (init?.method ?? "GET").toUpperCase(),
      url,
      baseUrl: `${parsed.origin}${parsed.pathname}`,
      searchParams: Object.fromEntries(parsed.searchParams.entries()),
      headers: Object.fromEntries(headers.entries()),
      body: typeof rawBody === "string" ? rawBody : null,
    };
    calls.push(recorded);

    const route = routes.find(
      (candidate) =>
        candidate.method.toUpperCase() === recorded.method &&
        candidate.url === recorded.baseUrl,
    );
    if (route === undefined) {
      return Response.json(
        {
          message: `no fetch route for ${recorded.method} ${recorded.baseUrl}`,
        },
        { status: 404 },
      );
    }
    const status = route.status ?? 200;
    const body: BodyInit | null =
      route.bytes !== undefined
        ? new Uint8Array(route.bytes)
        : route.text !== undefined
          ? route.text
          : route.json !== undefined
            ? JSON.stringify(route.json)
            : null;
    const isJson =
      route.json !== undefined &&
      route.bytes === undefined &&
      route.text === undefined;
    return new Response(body, {
      status,
      headers: {
        ...(isJson ? { "content-type": "application/json" } : {}),
        ...route.headers,
      },
    });
  };
  vi.stubGlobal("fetch", fetchStub);
  return {
    calls,
    lastCall(): RecordedFetch {
      const last = calls.at(-1);
      if (last === undefined) {
        throw new Error("expected at least one fetch call");
      }
      return last;
    },
  };
}
