package ingester

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// LogEntry single ingested log record with stream labels.
type LogEntry struct {
	Timestamp time.Time
	Line      []byte
	Labels    map[string]string
}

// Chunk holds batch of log entries belonging to single label stream.
type Chunk struct {
	StreamKey string
	Labels    map[string]string
	Entries   []LogEntry
	RawBytes  int
	CreatedAt time.Time
}

// StreamKey builds deterministic label set for grouping log entries.
func StreamKey(labels map[string]string) string {
	if len(labels) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys) // sort to get same result for diff. ordered labels.
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%s", k, labels[k]))
	}

	return "{" + strings.Join(parts, ",") + "}"
}
