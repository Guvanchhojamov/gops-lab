package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"io"
	"sort"
	"strings"
)

type S3Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}
type S3Storage struct {
	client *minio.Client
	bucket string
}

func NewS3Storage(ctx context.Context, cnf S3Config) (*S3Storage, error) {
	client, err := minio.New(cnf.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cnf.AccessKey, cnf.SecretKey, ""),
		Secure: cnf.UseSSL,
	})
	if err != nil {
		return nil, err
	}
	exists, err := client.BucketExists(ctx, cnf.Bucket)
	if err != nil {
		return nil, fmt.Errorf("failed to check if bucket exists: %w", err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, cnf.Bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("failed to create bucket: %w", err)
		}
	}
	return &S3Storage{
		client: client,
		bucket: cnf.Bucket,
	}, nil
}

func (s *S3Storage) Put(ctx context.Context, key string, data []byte) error {
	reader := bytes.NewReader(data)
	if _, err := s.client.PutObject(ctx, s.bucket, key, reader, int64(len(data)), minio.PutObjectOptions{}); err != nil {
		return fmt.Errorf("failed to put data to bucket: %w", err)
	}
	return nil
}

func (s *S3Storage) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get object: %w", err)
	}
	defer obj.Close()
	data, err := io.ReadAll(obj)
	if err != nil {
		var errResp minio.ErrorResponse
		if errors.As(err, &errResp) && errResp.Code == minio.NoSuchKey {
			return nil, ErrChunkNotFound
		}
		return nil, fmt.Errorf("failed to read object: %w", err)
	}
	return data, nil
}
func (s *S3Storage) List(ctx context.Context, key string) ([]string, error) {
	ops := minio.ListObjectsOptions{
		Prefix:    strings.TrimPrefix(key, "/"),
		Recursive: true,
	}
	result := make([]string, 0)
	objInfo := s.client.ListObjects(ctx, s.bucket, ops)
	for obj := range objInfo {
		if obj.Err != nil {
			return nil, fmt.Errorf("failed to list objects: %w, prefix: %s", obj.Err, ops.Prefix)
		}
		result = append(result, obj.Key)
	}
	sort.Strings(result)
	return result, nil
}
