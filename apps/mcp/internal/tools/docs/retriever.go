package docs

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
)

// RetrievedDoc is one ranked chunk.
type RetrievedDoc struct {
	ID       string         `json:"id"`
	Content  string         `json:"content"`
	Metadata map[string]any `json:"metadata"`
	Score    float64        `json:"score"`
}

// Retrieve embeds query and returns the top limit chunks by cosine similarity.
// Scores are mapped from [-1, 1] onto [0, 1].
func Retrieve(ctx context.Context, store *Context, query string, limit int) ([]RetrievedDoc, error) {
	if limit <= 0 {
		return nil, nil
	}
	vector, err := store.Embedder.EmbedText(ctx, query)
	if err != nil {
		return nil, err
	}
	queryVector := NormalizeVector(vector)
	tx, err := store.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	cache, err := ensureCache(ctx, store, tx)
	if err != nil {
		return nil, err
	}
	if len(cache.IDs) == 0 || len(queryVector) != cache.Dim {
		return nil, nil
	}
	type scored struct {
		index int
		score float32
	}
	limit = min(limit, len(cache.IDs))
	best := make([]scored, 0, limit+1)
	for i := range cache.IDs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		offset := i * cache.Dim
		var sum float64
		for d := 0; d < cache.Dim; d++ {
			sum += float64(cache.Matrix[offset+d]) * float64(queryVector[d])
		}
		dot := float32(sum)
		if dot < -1 {
			dot = -1
		} else if dot > 1 {
			dot = 1
		}
		if len(best) == limit && dot <= best[len(best)-1].score {
			continue
		}
		at := len(best)
		for at > 0 && best[at-1].score < dot {
			at--
		}
		best = append(best, scored{})
		copy(best[at+1:], best[at:])
		best[at] = scored{index: i, score: dot}
		if len(best) > limit {
			best = best[:limit]
		}
	}
	read, err := tx.PrepareContext(ctx, `SELECT content, metadata FROM chunks WHERE id = ?`)
	if err != nil {
		return nil, err
	}
	defer read.Close()
	docs := make([]RetrievedDoc, 0, len(best))
	for _, hit := range best {
		var content, rawMeta string
		err := read.QueryRowContext(ctx, cache.IDs[hit.index]).Scan(&content, &rawMeta)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		docs = append(docs, RetrievedDoc{
			ID:       cache.IDs[hit.index],
			Content:  content,
			Metadata: parseMetadata(rawMeta),
			Score:    (1 + float64(hit.score)) / 2,
		})
	}
	return docs, nil
}

func ensureCache(ctx context.Context, store *Context, tx *sql.Tx) (*VectorCache, error) {
	store.cacheMu.Lock()
	defer store.cacheMu.Unlock()
	revision, err := readMeta(ctx, tx, "vector_revision")
	if err != nil {
		return nil, err
	}
	if store.Cache != nil && store.Cache.Revision == revision {
		return store.Cache, nil
	}
	dimText, err := readMeta(ctx, tx, "dim")
	if err != nil {
		return nil, err
	}
	dim, _ := strconv.Atoi(dimText)
	rows, err := tx.QueryContext(ctx, `SELECT id, vector FROM chunks ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	var matrix []float32
	for rows.Next() {
		var id string
		var blob []byte
		if err := rows.Scan(&id, &blob); err != nil {
			return nil, err
		}
		if dim <= 0 || len(blob) != dim*4 {
			continue
		}
		matrix = append(matrix, BlobToVector(blob, dim)...)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cache := &VectorCache{Revision: revision, Dim: dim, IDs: ids, Matrix: matrix}
	store.Cache = cache
	return cache, nil
}

func parseMetadata(raw string) map[string]any {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed == nil {
		return map[string]any{}
	}
	return parsed
}
