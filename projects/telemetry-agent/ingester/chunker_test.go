package ingester

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"github.com/klauspost/compress/snappy"
	"io"
	"testing"
	"time"
)

func TestStreamKeyDeterministic(t *testing.T) {
	k1 := StreamKey(map[string]string{"env": "prod", "job": "api", "level": "info"})
	k2 := StreamKey(map[string]string{"level": "info", "env": "prod", "job": "api"})

	if k1 != k2 {
		t.Fatalf("expected identical StreamKey regardless of map order, got %q vs %q", k1, k2)
	}
}

func TestChunkerFlushesOnMaxEntries(t *testing.T) {
	c := NewChunker(ChunkConfig{
		MaxEntries: 3,
		MaxBytes:   1024 * 1024,
		MaxAge:     time.Minute,
	})

	now := time.Unix(1700000000, 0).UTC()
	labels := map[string]string{"job": "app", "env": "dev"}

	if got := c.AddEntry(LogEntry{Line: []byte("one"), Labels: labels}, now); got != nil {
		t.Fatalf("expected nil chunk on entry 1")
	}
	if got := c.AddEntry(LogEntry{Line: []byte("two"), Labels: labels}, now); got != nil {
		t.Fatalf("expected nil chunk on entry 2")
	}
	sealed := c.AddEntry(LogEntry{Line: []byte("three"), Labels: labels}, now)
	if sealed == nil {
		t.Fatalf("expected sealed chunk on entry 3 (MaxEntries=3)")
	}
	if len(sealed.Entries) != 3 {
		t.Fatalf("expected 3 entries in sealed chunk, got %d", len(sealed.Entries))
	}
	if sealed.RawBytes != len("onetwothree") {
		t.Fatalf("expected RawBytes=%d, got %d", len("onetwothree"), sealed.RawBytes)
	}
}

func TestChunkerFlushesOnMaxBytes(t *testing.T) {
	c := NewChunker(ChunkConfig{
		MaxEntries: 100,
		MaxBytes:   10,
		MaxAge:     time.Minute,
	})

	now := time.Unix(1700000000, 0).UTC()
	labels := map[string]string{"job": "app"}

	if got := c.AddEntry(LogEntry{Line: []byte("123456"), Labels: labels}, now); got != nil {
		t.Fatalf("expected nil chunk before MaxBytes")
	}
	sealed := c.AddEntry(LogEntry{Line: []byte("7890"), Labels: labels}, now)
	if sealed == nil {
		t.Fatalf("expected sealed chunk when reaching MaxBytes=10")
	}
	if sealed.RawBytes != 10 {
		t.Fatalf("expected RawBytes=10, got %d", sealed.RawBytes)
	}
}

func TestChunkerFlushExpired(t *testing.T) {
	c := NewChunker(ChunkConfig{
		MaxEntries: 100,
		MaxBytes:   1024 * 1024,
		MaxAge:     5 * time.Second,
	})

	t0 := time.Unix(1700000000, 0).UTC()
	_ = c.AddEntry(LogEntry{Line: []byte("old-log"), Labels: map[string]string{"stream": "old"}}, t0)
	_ = c.AddEntry(LogEntry{Line: []byte("new-log"), Labels: map[string]string{"stream": "new"}}, t0.Add(4*time.Second))

	expired := c.FlushExpired(t0.Add(5 * time.Second))
	if len(expired) != 1 {
		t.Fatalf("expected 1 expired chunk, got %d", len(expired))
	}
	if expired[0].StreamKey != StreamKey(map[string]string{"stream": "old"}) {
		t.Fatalf("unexpected expired stream: %s", expired[0].StreamKey)
	}
	if c.ActiveStreamCount() != 1 {
		t.Fatalf("expected 1 active stream remaining, got %d", c.ActiveStreamCount())
	}
}

func TestEncodeChunkCodecs(t *testing.T) {
	c := NewChunker(DefaultChunkConfig())
	now := time.Unix(1700000000, 0).UTC()
	chunk := &Chunk{
		StreamKey: StreamKey(map[string]string{"job": "test"}),
		Entries: []LogEntry{
			{Timestamp: now, Line: []byte("hello log line")},
			{Timestamp: now.Add(time.Second), Line: []byte("second log line")},
		},
		RawBytes: len("hello log line") + len("second log line"),
	}

	// Snappy round-trip check
	snappyEnc, err := c.EncodeChunk(chunk, CompressionSnappy)
	if err != nil {
		t.Fatalf("snappy encode failed: %v", err)
	}
	decodedSnappy, err := snappy.Decode(nil, snappyEnc.Data)
	if err != nil {
		t.Fatalf("snappy decode failed: %v", err)
	}
	assertDecodedLines(t, decodedSnappy, []string{"hello log line", "second log line"})

	// Gzip round-trip check
	gzipEnc, err := c.EncodeChunk(chunk, CompressionGzip)
	if err != nil {
		t.Fatalf("gzip encode failed: %v", err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gzipEnc.Data))
	if err != nil {
		t.Fatalf("gzip reader failed: %v", err)
	}
	decodedGzip, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("gzip read failed: %v", err)
	}
	assertDecodedLines(t, decodedGzip, []string{"hello log line", "second log line"})
}

func assertDecodedLines(t *testing.T, buf []byte, wantLines []string) {
	t.Helper()
	var got []string
	offset := 0
	for offset < len(buf) {
		if len(buf)-offset < 12 {
			t.Fatalf("truncated frame header at offset %d", offset)
		}
		lineLen := int(binary.BigEndian.Uint32(buf[offset+8 : offset+12]))
		offset += 12
		if len(buf)-offset < lineLen {
			t.Fatalf("truncated line payload at offset %d", offset)
		}
		got = append(got, string(buf[offset:offset+lineLen]))
		offset += lineLen
	}
	if len(got) != len(wantLines) {
		t.Fatalf("got %d lines, want %d", len(got), len(wantLines))
	}
	for i := range wantLines {
		if got[i] != wantLines[i] {
			t.Fatalf("line %d = %q, want %q", i, got[i], wantLines[i])
		}
	}
}
