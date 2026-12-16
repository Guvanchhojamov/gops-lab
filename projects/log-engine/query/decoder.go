package query

import (
	"encoding/json"
	"fmt"
	"github.com/klauspost/compress/snappy"
	"path"
	"strings"
)

type ChunkDecoder interface {
	Decode(chunkKey string, data []byte) ([]LogRecord, error)
}

type DefaultChunkDecoder struct{}

func (d DefaultChunkDecoder) Decode(chunkKey string, data []byte) ([]LogRecord, error) {
	ext := strings.ToLower(path.Ext(chunkKey))
	raw := data

	switch ext {
	case ".snappy":
		decoded, err := snappy.Decode(nil, data)
		if err != nil {
			return nil, fmt.Errorf("decoding snappy: %w", err)
		}
		raw = decoded
	case ".json", ".jsonl", ".ndjson", ".ndjsonl":
		// already raw data
	default:
		return []LogRecord{}, fmt.Errorf("unknown chunk extension: %s", ext)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	records := make([]LogRecord, 0, len(lines))
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		var record LogRecord
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &record) == nil && record.Line != "" {
			records = append(records, record)
			continue
		}
		records = append(records, LogRecord{
			Line:     line,
			ChunkKey: chunkKey,
		})
	}
	return records, nil
}
