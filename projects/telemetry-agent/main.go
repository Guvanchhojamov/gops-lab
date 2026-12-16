package main

import (
	"context"
	"errors"
	"fmt"
	apiv1 "github.com/Guvanchhojamov/gops-lab/projects/log-engine/api"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/exporter"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/ingester"
	"github.com/Guvanchhojamov/gops-lab/projects/telemetry-agent/metrics"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
	"net/http"
	"os"
	"os/signal"
	"strings"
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

	pusher, err := exporter.NewLogGRPCPusher(exporter.PusherConfig{
		Addr:        envOrDefault("LOG_ENGINE_ADDR", "localhost:9090"),
		Tenant:      envOrDefault("LOG_TENANT", "default"),
		StreamKey:   envOrDefault("LOG_STREAM_KEY", "telemetry-agent"),
		Codec:       string(codec),
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		logrus.Fatalf("Failed to init pusher: %v", err)
	}
	defer func() {
		if err := pusher.Close(); err != nil {
			logrus.Errorf("failed to close pusher: %v", err)
		}
	}()

	pushMode := strings.ToLower(strings.TrimSpace(envOrDefault("LOG_PUSH_MODE", "encoded")))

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

		if pushMode == "raw" {
			logEngineEntries := make([]*apiv1.LogEntry, 0, len(chunk.Entries))
			for _, entry := range chunk.Entries {
				logEngineEntries = append(logEngineEntries, &apiv1.LogEntry{
					Line:              entry.Line,
					Labels:            entry.Labels,
					TimestampUnixNano: entry.Timestamp.UnixNano(),
				})
			}
			res, pushErr := pusher.PushRawEntries(ctx, logEngineEntries)
			if pushErr != nil {
				logrus.Errorf("failed to push raw logs: %v", pushErr)
				return
			}
			collector.ChunksFlushed.WithLabelValues("raw", reason).Inc()
			logrus.Infof("pushed raw chunk stream=%s reason=%s entries=%d chunks_stored=%d",
				chunk.StreamKey, reason, len(logEngineEntries), res.GetChunksStored())
			return
		}

		encoded, err := chunker.EncodeChunk(chunk, codec)
		if err != nil {
			collector.EncodeErrors.WithLabelValues(string(codec)).Inc()
			logrus.Errorf("Failed to encode chunk: %v", err)
			return
		}

		result, pushErr := pusher.PushEncodedChunk(ctx, string(encoded.Codec), encoded.Data)
		if pushErr != nil {
			logrus.Errorf("failed to push encoded chunk: %v", pushErr)
			return
		}

		collector.ChunksFlushed.WithLabelValues(string(encoded.Codec), reason).Inc()
		collector.EncodedChunkSize.WithLabelValues(string(encoded.Codec)).Observe(float64(encoded.CompressedSz))
		logrus.Infof("flushed chunk stream=%s reason=%s codec=%s entries=%d raw=%dB compressed=%dB chunk_stored=%d",
			encoded.StreamKey, reason, encoded.Codec, encoded.EntriesCount, encoded.UncompressedSz, encoded.CompressedSz,
			result.GetChunksStored())
	}

	//Start prometeus metrics server.
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:    metricsAddr,
		Handler: mux,
	}

	go func() {
		logrus.Infof("Starting telemetry-agent tenant=%s stream_key=%s target=%s",
			envOrDefault("LOG_TENANT", "default"),
			envOrDefault("LOG_STREAM_KEY", "telemetry-agent"),
			envOrDefault("LOG_ENGINE_ADDR", "localhost:9090"),
		)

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
				seq++
				collector.ActiveChunks.Set(float64(chunker.ActiveStreamCount()))
			}
		}
	}()

	<-ctx.Done()
	logrus.Infof("Shutting down telemetry-agent. Flushing remaining chunks...")
	wg.Wait()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, ch := range chunker.FlushAll() {
		handleChunkWithMetrics(ch, "shutdown")
	}
	collector.ActiveChunks.Set(0)

	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logrus.Errorf("Error shutting down telemetry-agent server: %v", err)
	}
	os.Exit(0)
}

func envOrDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok || strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}
