package query

import (
	"context"
	"errors"
	"fmt"
	"github.com/Guvanchhojamov/gops-lab/projects/log-engine/storage"
	"sort"
	"strings"
)

type Engine struct {
	store   storage.ChunkStorage
	decoder ChunkDecoder
}

func NewEngine(store storage.ChunkStorage, decoder ChunkDecoder) *Engine {
	if decoder == nil {
		decoder = DefaultChunkDecoder{}
	}
	return &Engine{
		store:   store,
		decoder: decoder,
	}
}

func (e *Engine) Execute(ctx context.Context, q LogQuery, onChunk func(key string, data []byte) error) error {
	for i := range q.LineFilters {
		if err := q.LineFilters[i].compile(); err != nil {
			return fmt.Errorf("line-filters: %w", err)
		}
	}

	prefix := buildPrefix(q)
	keys, err := e.store.List(ctx, prefix)
	if err != nil {
		return fmt.Errorf("keys list: %w", err)
	}
	sort.Strings(keys)

	matchedLines := 0
	hasFilters := q.StartUnixNano != 0 || q.EndUnixNano != 0 || len(q.Labels) > 0 || len(q.LineFilters) > 0

	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}

		data, err := e.store.Get(ctx, key)
		if err != nil {
			if errors.Is(err, storage.ErrChunkNotFound) {
				continue
			}
			return fmt.Errorf("get chunk %s: %w", key, err)
		}

		if !hasFilters {
			if err := onChunk(key, data); err != nil {
				return fmt.Errorf("onChunk %s: %w", key, err)
			}
			matchedLines++
			if q.Limit > 0 && matchedLines >= q.Limit {
				return nil
			}
			continue
		}

		records, err := e.decoder.Decode(key, data)
		if err != nil {
			return fmt.Errorf("decode %s: %w", key, err)
		}

		chunkMatched := false
		for _, rec := range records {
			if rec.ChunkKey == "" {
				rec.ChunkKey = key
			}
			if !matchesQuery(rec, q) {
				continue
			}
			chunkMatched = true
			matchedLines++
			if q.Limit > 0 && matchedLines >= q.Limit {
				break
			}
		}

		if chunkMatched {
			if err := onChunk(key, data); err != nil {
				return fmt.Errorf("onChunk %s: %w", key, err)
			}
		}

		if q.Limit > 0 && matchedLines >= q.Limit {
			return nil
		}
	}

	return nil
}

func buildPrefix(q LogQuery) string {
	if p := strings.TrimSpace(q.Prefix); p != "" {
		return p
	}
	tenant := strings.TrimSpace(q.Tenant)
	if tenant == "" {
		tenant = "default"
	}
	stream := strings.Trim(strings.TrimSpace(q.StreamKey), "/")
	if stream != "" {
		return tenant + "/" + stream + "/"
	}
	return tenant + "/"
}

func matchesQuery(rec LogRecord, q LogQuery) bool {
	if q.StartUnixNano != 0 && rec.TimestampUnixNano != 0 && rec.TimestampUnixNano < q.StartUnixNano {
		return false
	}
	if q.EndUnixNano != 0 && rec.TimestampUnixNano != 0 && rec.TimestampUnixNano > q.EndUnixNano {
		return false
	}
	for k, want := range q.Labels {
		if rec.Labels[k] != want {
			return false
		}
	}
	for _, f := range q.LineFilters {
		if !f.Match(rec.Line) {
			return false
		}
	}
	return true
}
