import type { DocsContext, VectorCache } from "./store.js";
import { readVectorRevision, readMeta } from "./store.js";
import { blobToVector, normalizeVector } from "./utils.js";

export interface RetrievedDoc {
  id: string;
  content: string;
  metadata: Record<string, unknown>;
  score: number;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseMetadata(raw: unknown): Record<string, unknown> {
  if (typeof raw !== "string") {
    return {};
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    return isRecord(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function buildCache(ctx: DocsContext, revision: string | null): VectorCache {
  const dim = Number(readMeta(ctx.db, "dim"));
  if (!Number.isInteger(dim) || dim <= 0) {
    return { revision, dim: 0, ids: [], matrix: new Float32Array(0) };
  }

  const count = Number(
    ctx.db.prepare("SELECT count(*) AS count FROM chunks").get()?.["count"],
  );
  const matrix = new Float32Array(count * dim);
  const ids: string[] = [];
  for (const { id, vector } of ctx.db
    .prepare("SELECT id, vector FROM chunks ORDER BY rowid")
    .iterate()) {
    if (typeof id !== "string" || !(vector instanceof Uint8Array)) {
      continue;
    }
    if (vector.byteLength !== dim * 4) {
      continue;
    }
    matrix.set(blobToVector(vector, dim), ids.length * dim);
    ids.push(id);
  }
  return {
    revision,
    dim,
    ids,
    matrix: matrix.subarray(0, ids.length * dim),
  };
}

function ensureCache(ctx: DocsContext): VectorCache {
  const revision = readVectorRevision(ctx.db);
  const cache = ctx.cache;
  if (cache?.revision === revision) {
    return cache;
  }
  const rebuilt = buildCache(ctx, revision);
  ctx.cache = rebuilt;
  return rebuilt;
}

interface Scored {
  index: number;
  score: number;
}

export async function retrieve(
  ctx: DocsContext,
  query: string,
  limit: number,
  signal?: AbortSignal,
): Promise<RetrievedDoc[]> {
  if (limit <= 0) {
    return [];
  }
  const queryVector = normalizeVector(
    await ctx.embedder.embedText(query, signal),
  );
  ctx.db.exec("BEGIN");
  try {
    return findMatches(ctx, queryVector, limit);
  } finally {
    ctx.db.exec("ROLLBACK");
  }
}

function findMatches(
  ctx: DocsContext,
  queryVector: Float32Array,
  limit: number,
): RetrievedDoc[] {
  const cache = ensureCache(ctx);
  if (cache.ids.length === 0 || queryVector.length !== cache.dim) {
    return [];
  }

  const best: Scored[] = [];
  for (let i = 0; i < cache.ids.length; i++) {
    const offset = i * cache.dim;
    let dot = 0;
    for (let d = 0; d < cache.dim; d++) {
      dot += cache.matrix[offset + d] * queryVector[d];
    }
    const score = Math.fround(Math.max(-1, Math.min(1, dot)));
    if (best.length === limit && score <= best[best.length - 1].score) {
      continue;
    }
    let at = best.length;
    while (at > 0 && best[at - 1].score < score) {
      at--;
    }
    best.splice(at, 0, { index: i, score });
    if (best.length > limit) {
      best.pop();
    }
  }

  const read = ctx.db.prepare(
    "SELECT content, metadata FROM chunks WHERE id = ?",
  );

  const docs: RetrievedDoc[] = [];
  for (const hit of best) {
    const row = read.get(cache.ids[hit.index]) as
      { content?: unknown; metadata?: unknown } | undefined;
    if (row === undefined) {
      continue;
    }
    docs.push({
      id: cache.ids[hit.index],
      content: typeof row.content === "string" ? row.content : "",
      metadata: parseMetadata(row.metadata),
      score: (1 + hit.score) / 2,
    });
  }
  return docs;
}
