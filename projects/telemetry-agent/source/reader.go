package source

import (
	"bufio"
	"context"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/ingester"
	"io"
	"time"
)

func ReadLines(ctx context.Context, r io.Reader, labels map[string]string, out chan<- ingester.LogEntry) error {
	scanner := bufio.NewScanner(r)
	// Allow lines up to 1 MiB instead of the default 64 KiB token limit.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		lineCopy := append([]byte(nil), scanner.Bytes()...)
		entry := ingester.LogEntry{
			Timestamp: time.Now().UTC(),
			Line:      lineCopy,
			Labels:    labels,
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- entry:
		}
	}

	return scanner.Err()
}
