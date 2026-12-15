package storage

import (
	"context"
	"errors"
)

var ErrChunkNotFound = errors.New("chunk not found")

type ChunkStorage interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	List(ctx context.Context, key string) ([]string, error)
}
