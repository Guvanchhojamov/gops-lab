//go:build integration

package storage

import (
	"context"
	"errors"
	"fmt"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"os"
	"strings"
	"testing"
	"time"
)

func testS3Config(t *testing.T) S3Config {
	t.Helper()

	endpoint := envOr("MINIO_ENDPOINT", "localhost:9000")
	accessKey := envOr("MINIO_ACCESS_KEY", "minioadmin")
	secretKey := envOr("MINIO_SECRET_KEY", "minioadmin")
	useSSL := strings.EqualFold(envOr("MINIO_USE_SSL", "false"), "true")

	bucket := fmt.Sprintf("log-chunks-test-%d", time.Now().UnixNano())
	bucket = strings.ToLower(bucket)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		client, err := minio.New(endpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
			Secure: useSSL,
		})
		if err != nil {
			return
		}
		for obj := range client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true}) {
			if obj.Err == nil && obj.Key != "" {
				_ = client.RemoveObject(ctx, bucket, obj.Key, minio.RemoveObjectOptions{})
			}
		}
		_ = client.RemoveBucket(ctx, bucket)
	})

	return S3Config{
		Endpoint:  endpoint,
		AccessKey: accessKey,
		SecretKey: secretKey,
		Bucket:    bucket,
		UseSSL:    useSSL,
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func TestS3StorePutGetListAndNotFound(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cfg := testS3Config(t)
	store, err := NewS3Storage(ctx, cfg)
	if err != nil {
		t.Fatalf("NewS3Store failed (is MinIO running on %s?): %v", cfg.Endpoint, err)
	}

	k1 := "tenant-a/job-api/2026-12-12/001.snappy"
	k2 := "tenant-a/job-api/2026-12-12/002.snappy"
	kOther := "tenant-b/job-web/2026-12-12/001.snappy"

	if err := store.Put(ctx, k1, []byte("chunk-one-payload")); err != nil {
		t.Fatalf("Put(%q) failed: %v", k1, err)
	}
	if err := store.Put(ctx, k2, []byte("chunk-two-payload")); err != nil {
		t.Fatalf("Put(%q) failed: %v", k2, err)
	}
	if err := store.Put(ctx, kOther, []byte("other-tenant-payload")); err != nil {
		t.Fatalf("Put(%q) failed: %v", kOther, err)
	}

	got, err := store.Get(ctx, k1)
	if err != nil {
		t.Fatalf("Get(%q) failed: %v", k1, err)
	}
	if string(got) != "chunk-one-payload" {
		t.Fatalf("Get(%q) = %q, want %q", k1, string(got), "chunk-one-payload")
	}

	listed, err := store.List(ctx, "tenant-a/job-api/")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(listed) != 2 || listed[0] != k1 || listed[1] != k2 {
		t.Fatalf("List returned %v, want [%s %s]", listed, k1, k2)
	}

	if _, err := store.Get(ctx, "tenant-a/job-api/missing.snappy"); !errors.Is(err, ErrChunkNotFound) {
		t.Fatalf("Get missing key error = %v, want ErrNotFound", err)
	}
}
