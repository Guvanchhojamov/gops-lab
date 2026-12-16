package apiv1

import (
	"fmt"
	"github.com/Guvanchhojamov/gops-lab/projects/log-engine/query"
	"github.com/Guvanchhojamov/gops-lab/projects/log-engine/storage"
	"github.com/sirupsen/logrus"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

type Server struct {
	UnimplementedLogIngestServiceServer
	store       storage.ChunkStorage
	queryEngine *query.Engine
	seq         atomic.Uint64
}

func NewServer(store storage.ChunkStorage, qEngine *query.Engine) (*Server, error) {
	if store == nil {
		return nil, fmt.Errorf("nil chunk storage")
	}
	if qEngine == nil {
		qEngine = query.NewEngine(store, query.DefaultChunkDecoder{})
	}
	return &Server{
		store:       store,
		queryEngine: qEngine,
	}, nil
}

func (s *Server) PushStream(stream LogIngestService_PushStreamServer) error {
	ctx := stream.Context()
	var (
		batches uint64
		chunks  uint64
		entries uint64
	)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		batch, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&PushResult{
				BatchesReceived: batches,
				EntriesReceived: entries,
				ChunksStored:    chunks,
			})
		}
		if err != nil {
			return err
		}
		batches += 1
		entries += uint64(len(batch.GetEntries()))
		payload := batch.GetEncodedChunk()
		if len(payload) == 0 {
			payload = serializeEntries(batch.GetEntries())
		}
		tenant := sanitizeSegment(batch.GetTenant(), "default")
		streamKey := sanitizeSegment(batch.GetStreamKey(), "unlabeled")
		codec := sanitizeSegment(batch.GetCodec(), "raw")
		now := time.Now().UTC()
		n := s.seq.Add(1)
		key := fmt.Sprintf("%s/%s/%s/%d-%06d.%s",
			tenant,
			streamKey,
			now.Format(time.DateOnly),
			now.UnixNano(),
			n,
			codec,
		)
		if err := s.store.Put(ctx, key, payload); err != nil {
			return fmt.Errorf("put chunk: %w", err)
		}
		chunks += 1

		logrus.Infof("stored: %s", key)
	}
}

func (s *Server) QueryChunks(req *QueryRequest, stream LogIngestService_QueryChunksServer) error {
	ctx := stream.Context()
	q := query.LogQuery{
		Prefix:        req.GetPrefix(),
		Labels:        nil,
		StartUnixNano: req.GetStartUnixNano(),
		EndUnixNano:   req.GetEndUnixNano(),
	}

	onRecord := func(key string, data []byte) error {
		return stream.Send(&ChunkPayload{
			Key:  key,
			Data: data,
		})
	}

	return s.queryEngine.Execute(ctx, q, onRecord)

	//keys, err := s.store.List(ctx, req.GetPrefix())
	//if err != nil {
	//	return fmt.Errorf("list chunks: %w", err)
	//}
	//for _, key := range keys {
	//	if err = ctx.Err(); err != nil {
	//		return err
	//	}
	//	data, err := s.store.Get(ctx, key)
	//	if err != nil {
	//		return fmt.Errorf("get chunk: %w", err)
	//	}
	//	if err = stream.Send(&ChunkPayload{
	//		Key:  key,
	//		Data: data,
	//	}); err != nil {
	//		return err
	//	}
	//}
	//return nil
}

func serializeEntries(entries []*LogEntry) []byte {
	var out []byte
	for _, e := range entries {
		out = append(out, e.GetLine()...)
		if len(out) == 0 || out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
	}
	return out
}

func sanitizeSegment(val, fallback string) string {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) == 0 {
		return fallback
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_")
	return replacer.Replace(trimmed)
}
