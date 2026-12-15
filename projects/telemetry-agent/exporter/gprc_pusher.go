package exporter

import (
	"context"
	"fmt"
	apiv1 "github.com/Guvanchhojamov/gops-lab/projects/log-engine/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"time"
)

type PusherConfig struct {
	Addr        string        `json:"addr"`
	Tenant      string        `json:"tenant"`
	StreamKey   string        `json:"stream_key"`
	Codec       string        `json:"codec"`
	DialTimeout time.Duration `json:"dial_timeout"`
}

type LogGRPCPusher struct {
	cfg    PusherConfig
	conn   *grpc.ClientConn
	client apiv1.LogIngestServiceClient
}

func NewLogGRPCPusher(cfg PusherConfig) (*LogGRPCPusher, error) {
	if cfg.Addr == "" {
		cfg.Addr = "localhost:9090"
	}
	if cfg.Tenant == "" {
		cfg.Tenant = "default"
	}
	if cfg.StreamKey == "" {
		cfg.StreamKey = "telemetry-agent"
	}
	if cfg.Codec == "" {
		cfg.Codec = "raw"
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 5 * time.Second
	}

	dialOpt := grpc.WithTransportCredentials(insecure.NewCredentials())
	conn, err := grpc.NewClient(cfg.Addr, dialOpt)

	if err != nil {
		return nil, fmt.Errorf("failed to connect to target: %w", err)
	}
	return &LogGRPCPusher{
		cfg:    cfg,
		conn:   conn,
		client: apiv1.NewLogIngestServiceClient(conn),
	}, nil
}

func (p *LogGRPCPusher) PushRawEntries(ctx context.Context, entries []*apiv1.LogEntry) (*apiv1.PushResult, error) {
	stream, err := p.client.PushStream(ctx)
	if err != nil {
		return nil, fmt.Errorf("push raw entry stream: %w", err)
	}
	if err := stream.Send(&apiv1.LogBatch{
		Tenant:    p.cfg.Tenant,
		StreamKey: p.cfg.StreamKey,
		Entries:   entries,
		Codec:     p.cfg.Codec,
	}); err != nil {
		return nil, fmt.Errorf("stream raw entry send: %w", err)
	}
	result, err := stream.CloseAndRecv()
	if err != nil {
		return nil, fmt.Errorf("close raw entry stream: %w", err)
	}
	return result, nil
}

func (p *LogGRPCPusher) PushEncodedChunk(ctx context.Context, codec string, chunk []byte) (*apiv1.PushResult, error) {
	if codec == "" {
		p.cfg.Codec = codec
	}
	stream, err := p.client.PushStream(ctx)
	if err != nil {
		return nil, fmt.Errorf("push encoded chunk stream: %w", err)
	}
	if err := stream.Send(&apiv1.LogBatch{
		Tenant:       p.cfg.Tenant,
		StreamKey:    p.cfg.StreamKey,
		Codec:        p.cfg.Codec,
		EncodedChunk: chunk,
	}); err != nil {
		return nil, fmt.Errorf("stream encoded chunk send: %w", err)
	}
	result, err := stream.CloseAndRecv()
	if err != nil {
		return nil, fmt.Errorf("close encoded chunk stream: %w", err)
	}
	return result, nil
}

func (p *LogGRPCPusher) Close() error {
	if p.conn == nil {
		return nil
	}
	return p.conn.Close()
}
