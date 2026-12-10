package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type LocalStorage struct {
	root string
}

func NewLocalStorage(rootDir string) (*LocalStorage, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory must not be empty")
	}

	if err := os.MkdirAll(rootDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create root directory: %w", err)
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create log-engine directory: %w", err)
	}

	return &LocalStorage{root: absRoot}, nil
}

func (ls *LocalStorage) Put(ctx context.Context, key string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := ls.resolvePath(key)
	if err != nil {
		return fmt.Errorf("failed to resolve path: %w", err)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create chunk directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed write chunk to tmp file: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed sync chunk to tmp file: %w", err)
	}

	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed close chunk tmp file: %w", err)
	}
	if err = os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed rename chunk tmp file to target name: %w", err)
	}
	return nil
}

func (ls *LocalStorage) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, err := ls.resolvePath(key)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrChunkNotFound
		}
		return nil, fmt.Errorf("failed to read chunk file: %w", err)
	}
	return data, nil
}

func (ls *LocalStorage) List(ctx context.Context, prefix string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	normPrefix := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(prefix)), "/")

	var keys []string
	err := filepath.WalkDir(ls.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !d.IsDir() {
			return nil
		}

		if strings.HasPrefix(d.Name(), ".tmp-") {
			return nil
		}

		relPath, err := filepath.Rel(ls.root, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(relPath)
		if normPrefix != "" || strings.HasPrefix(key, normPrefix) {
			keys = append(keys, key)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list chunks: %w", err)
	}
	sort.Strings(keys)
	return keys, nil
}

func (ls *LocalStorage) resolvePath(key string) (string, error) {
	cleaned := filepath.Clean("/" + strings.TrimPrefix(key, "/"))
	rel := strings.TrimPrefix(cleaned, "/")
	if rel == "" {
		return "", fmt.Errorf("invalid empty key")
	}
	fullPath := filepath.Join(ls.root, rel)
	if fullPath != ls.root && !strings.HasPrefix(fullPath, ls.root+string(os.PathSeparator)) {
		return "", fmt.Errorf("key escapes storage root: %s", fullPath)
	}
	return fullPath, nil
}
