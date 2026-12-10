package ingester

import (
	"bytes"
	"sync"
	"time"
)

type ChunkConfig struct {
	MaxEntries int
	MaxBytes   int
	MaxAge     time.Duration
}

func DefaultChunkConfig() ChunkConfig {
	return ChunkConfig{
		MaxEntries: 100,
		MaxBytes:   64 * 1024, //64KiB
		MaxAge:     3 * time.Second,
	}
}

type streamBuffer struct {
	chunk *Chunk
}

type Chunker struct {
	cnf        ChunkConfig
	mu         sync.Mutex
	streams    map[string]*streamBuffer
	bufferPool sync.Pool
}

func NewChunker(cnf ChunkConfig) *Chunker {
	if cnf.MaxBytes < 0 {
		cnf.MaxBytes = DefaultChunkConfig().MaxBytes
	}
	if cnf.MaxEntries < 0 {
		cnf.MaxEntries = DefaultChunkConfig().MaxEntries
	}
	if cnf.MaxAge < 0 {
		cnf.MaxAge = DefaultChunkConfig().MaxAge
	}

	return &Chunker{
		cnf:     cnf,
		streams: make(map[string]*streamBuffer),
		bufferPool: sync.Pool{
			New: func() interface{} {
				return &bytes.Buffer{}
			},
		},
	}
}

func (c *Chunker) BorrowBuffer() *bytes.Buffer {
	buff := c.bufferPool.Get().(*bytes.Buffer)
	buff.Reset()
	return buff
}

func (c *Chunker) ReleaseBuffer(buff *bytes.Buffer) {
	if buff == nil {
		return
	}
	const maxPooledCap = 1 << 20 // 1 MiB
	if buff.Cap() > maxPooledCap {
		return
	}
	buff.Reset()
	c.bufferPool.Put(buff)
}

// AddEntry Adds new entry to its stream chunk and returns sealed chunk.
func (c *Chunker) AddEntry(entry LogEntry, now time.Time) *Chunk {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = now
	}
	key := StreamKey(entry.Labels)
	entryBytes := len(entry.Line)

	c.mu.Lock()
	defer c.mu.Unlock()

	sb, exists := c.streams[key]
	if !exists {
		sb = &streamBuffer{
			chunk: &Chunk{
				StreamKey: key,
				Labels:    cloneLabels(entry.Labels),
				Entries:   make([]LogEntry, 0, min(64, c.cnf.MaxEntries)),
				CreatedAt: now,
			},
		}
		c.streams[key] = sb
	}
	sb.chunk.Entries = append(sb.chunk.Entries, entry)
	sb.chunk.RawBytes += entryBytes

	if len(sb.chunk.Entries) >= c.cnf.MaxEntries || sb.chunk.RawBytes >= c.cnf.MaxBytes {
		sealed := sb.chunk
		delete(c.streams, key)
		return sealed
	}

	return nil
}

func (c *Chunker) FlushExpired(now time.Time) []*Chunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	var expiredChunks []*Chunk
	for key, sb := range c.streams {
		if now.Sub(sb.chunk.CreatedAt) >= c.cnf.MaxAge {
			expiredChunks = append(expiredChunks, sb.chunk)
			delete(c.streams, key)
		}
	}
	return expiredChunks
}

func (c *Chunker) FlushAll() []*Chunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	flushed := make([]*Chunk, 0, len(c.streams))
	for key, sb := range c.streams {
		flushed = append(flushed, sb.chunk)
		delete(c.streams, key)
	}
	return flushed
}

func (c *Chunker) ActiveStreamCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.streams)
}

func cloneLabels(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
