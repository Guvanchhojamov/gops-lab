package main

import (
	"context"
	"errors"
	"fmt"
	apiv1 "github.com/Guvanchhojamov/gops-lab/projects/log-engine/api"
	"github.com/Guvanchhojamov/gops-lab/projects/log-engine/query"
	"github.com/Guvanchhojamov/gops-lab/projects/log-engine/storage"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"net"
	"os"
	"os/signal"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	grpcAddr := envOrDefault("GRPC_ADDR", ":9090")
	store, err := buildStore(ctx)
	if err != nil {
		logrus.Fatalf("Failed to build store: %v", err)
	}

	queryEngine := query.NewEngine(store, query.DefaultChunkDecoder{})

	ingestSrv, err := apiv1.NewServer(store, queryEngine)

	if err != nil {
		logrus.Fatalf("Failed to create ingest server: %v", err)
	}
	listen, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		logrus.Fatalf("Failed to create listener: %v", err)
	}

	grpcServer := grpc.NewServer()
	apiv1.RegisterLogIngestServiceServer(grpcServer, ingestSrv)

	errChan := make(chan error, 1)
	go func() {
		logrus.Infof("grpc log-engine listening on %s", grpcAddr)
		if servErr := grpcServer.Serve(listen); servErr != nil && !errors.Is(servErr, grpc.ErrServerStopped) {
			errChan <- servErr
		}
		close(errChan)
	}()
	select {
	case <-ctx.Done():
		stop()
		logrus.Info("shutting down log-engine...")
	case srvErr := <-errChan:
		if srvErr != nil {
			logrus.Infof("grpc server error: %v", srvErr)
		}
		return
	}

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
		logrus.Info("log-engine stopped cleanly.")
	case <-time.After(3 * time.Second):
		logrus.Info("log-engine stop timed out, force stop.")
		grpcServer.Stop()
	}

}

func buildStore(ctx context.Context) (storage.ChunkStorage, error) {
	storageType := strings.ToLower(strings.TrimSpace(envOrDefault("STORAGE_TYPE", "local")))
	switch storageType {
	case "local":
		dir := envOrDefault("STORAGE_DIR", "./log-engine/data/chunks")
		return storage.NewLocalStorage(dir)
	case "s3", "minio":
		useSSL := strings.EqualFold(envOrDefault("USE_SSL", "false"), "true")
		return storage.NewS3Storage(ctx, storage.S3Config{
			Endpoint:  envOrDefault("S3_ENDPOINT", "localhost:9000"),
			AccessKey: envOrDefault("S3_ACCESS_KEY", "minioadmin"),
			SecretKey: envOrDefault("S3_SECRET_KEY", "minioadmin"),
			Bucket:    envOrDefault("S3_BUCKET", "log-chunks"),
			UseSSL:    useSSL,
		})
	default:
		return nil, fmt.Errorf("unknown storage type: %s", storageType)
	}
}
func envOrDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok || strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}
