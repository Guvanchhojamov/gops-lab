package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/ingester"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/metrics"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const (
	metricsAddr   = ":2112"
	flushInterval = 500 * time.Millisecond
	codec         = ingester.CompressionSnappy
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	collector := metrics.NewCollector(nil)
	chunker := ingester.NewChunker(ingester.ChunkConfig{
		MaxEntries: 50,
		MaxBytes:   32 * 1024, // 32 KiB
		MaxAge:     2 * time.Second,
	})

	var mu sync.Mutex

	handleChunkWithMetrics := func(chunk *ingester.Chunk, reason string) {
		if chunk == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()

		encoded, err := chunker.EncodeChunk(chunk, codec)
		if err != nil {
			collector.EncodeErrors.WithLabelValues(string(codec)).Inc()
			logrus.Errorf("Failed to encode chunk: %v", err)
			return
		}

		collector.ChunksFlushed.WithLabelValues(string(encoded.Codec), reason).Inc()
		collector.EncodedChunkSize.WithLabelValues(string(encoded.Codec)).Observe(float64(encoded.CompressedSz))
		logrus.Infof("flushed chunk stream=%s reason=%s codec=%s entries=%d raw=%dB compressed=%dB",
			encoded.StreamKey, reason, encoded.Codec, encoded.EntriesCount, encoded.UncompressedSz, encoded.CompressedSz)
	}

	//Start prometeus metrics server.
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:    metricsAddr,
		Handler: mux,
	}

	go func() {
		logrus.Infof("Serving metrics on http://localhost%s/metrics", metricsAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logrus.Printf("Error serving metrics on http://localhost%s/metrics: %v", metricsAddr, err)
		}
	}()

	// Periodic background flusher
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(flushInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				for _, c := range chunker.FlushExpired(now) {
					handleChunkWithMetrics(c, "age")
				}
				collector.ActiveChunks.Set(float64(chunker.ActiveStreamCount())) // TODO implement
			}
		}
	}()

	// We should use ReadLines function here to read events from some stream .log file stdout/stderr or any other resource.
	//wg.Add(1)
	//go func() {
	//	// TODO: add readlines with linesoutput channel.
	//}()

	// Simple producer for test. Source test.
	wg.Add(1)
	go func() {
		defer wg.Done()
		sampleTicker := time.NewTicker(100 * time.Millisecond)
		defer sampleTicker.Stop()
		var seq int

		for {
			select {
			case <-ctx.Done():
				return
			case now := <-sampleTicker.C:
				labels := map[string]string{
					"job":   "log-collector",
					"env":   "dev",
					"level": "info",
				}
				entry := ingester.LogEntry{
					Timestamp: now,
					Line:      []byte(fmt.Sprintf("seq=%d msg=heartbeat component=telemetry-agent", seq)),
					Labels:    labels,
				}
				collector.LinesInserted.WithLabelValues(ingester.StreamKey(labels)).Inc()
				if sealed := chunker.AddEntry(entry, now); sealed != nil {
					handleChunkWithMetrics(sealed, "count_or_size")
				}
				collector.ActiveChunks.Set(float64(chunker.ActiveStreamCount()))
			}
		}
	}()

	<-ctx.Done()
	logrus.Infof("Shutting down telemetry-agent. Flushing remaining chunks...")
	wg.Wait()
	for _, ch := range chunker.FlushAll() {
		handleChunkWithMetrics(ch, "shutdown")
	}
	collector.ActiveChunks.Set(0)

	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logrus.Errorf("Error shutting down telemetry-agent server: %v", err)
	}
	os.Exit(0)
}
