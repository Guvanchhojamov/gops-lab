package ingester

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"github.com/klauspost/compress/snappy"
	"sync"
)

type CompressionCodec string

const (
	CompressionNone   CompressionCodec = "none"
	CompressionSnappy CompressionCodec = "snappy"
	CompressionGzip   CompressionCodec = "gzip"
)

type EncodedChunk struct {
	StreamKey      string
	Codec          CompressionCodec
	EntriesCount   int
	UncompressedSz int
	CompressedSz   int
	Data           []byte
}

var gzipWriterPool = sync.Pool{
	New: func() interface{} {
		return gzip.NewWriter(bytes.NewBuffer(nil))
	},
}

var snappyWriterPool = sync.Pool{
	New: func() interface{} {
		return snappy.NewBufferedWriter(bytes.NewBuffer(nil))
	},
}

func (c *Chunker) EncodeChunk(chunk *Chunk, codec CompressionCodec) (*EncodedChunk, error) {
	if chunk == nil {
		return nil, fmt.Errorf("chunk is nil")
	}

	rawBuff := c.BorrowBuffer()
	defer c.ReleaseBuffer(rawBuff)

	var (
		lenBuff [4]byte
		tsBuff  [8]byte
	)
	for _, entry := range chunk.Entries {
		binary.BigEndian.PutUint64(tsBuff[:], uint64(entry.Timestamp.UnixNano()))
		_, _ = rawBuff.Write(tsBuff[:])

		binary.BigEndian.PutUint32(lenBuff[:], uint32(len(entry.Line)))
		_, _ = rawBuff.Write(lenBuff[:])

		rawBuff.Write(entry.Line)
	}
	rawBytes := rawBuff.Bytes()
	uncompressedLen := len(rawBytes)

	switch codec {
	case CompressionNone, "":
		out := make([]byte, uncompressedLen)
		copy(out, rawBytes)
		return &EncodedChunk{
			StreamKey:      chunk.StreamKey,
			Codec:          CompressionNone,
			EntriesCount:   len(chunk.Entries),
			UncompressedSz: uncompressedLen,
			CompressedSz:   len(out),
			Data:           out,
		}, nil

	case CompressionGzip:
		outBuff := c.BorrowBuffer()
		defer c.ReleaseBuffer(outBuff)

		zw := gzipWriterPool.Get().(*gzip.Writer)
		zw.Reset(outBuff)

		if _, err := zw.Write(rawBytes); err != nil {
			_ = zw.Close()
			gzipWriterPool.Put(zw)
			return nil, fmt.Errorf("gzip write failed: %w", err)
		}

		if err := zw.Close(); err != nil {
			gzipWriterPool.Put(zw)
			return nil, fmt.Errorf("gzip writer close failed: %w", err)
		}
		gzipWriterPool.Put(zw)
		out := make([]byte, outBuff.Len())
		copy(out, outBuff.Bytes())
		return &EncodedChunk{
			StreamKey:      chunk.StreamKey,
			Codec:          CompressionGzip,
			EntriesCount:   len(chunk.Entries),
			UncompressedSz: uncompressedLen,
			CompressedSz:   len(out),
			Data:           out,
		}, nil

	case CompressionSnappy:
		compressed := snappy.Encode(nil, rawBytes)
		return &EncodedChunk{
			StreamKey:      chunk.StreamKey,
			Codec:          CompressionSnappy,
			EntriesCount:   len(chunk.Entries),
			UncompressedSz: uncompressedLen,
			CompressedSz:   len(compressed),
			Data:           compressed,
		}, nil
	default:
		return nil, fmt.Errorf("unknown compression codec %q", string(codec))
	}
}
