package metrics

import "github.com/prometheus/client_golang/prometheus"

type Collector struct {
	LinesInserted    *prometheus.CounterVec
	ChunksFlushed    *prometheus.CounterVec
	EncodeErrors     *prometheus.CounterVec
	EncodedChunkSize *prometheus.HistogramVec
	ActiveChunks     prometheus.Gauge
}

func NewCollector(reg prometheus.Registerer) *Collector {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	c := &Collector{
		LinesInserted: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "telemetry_agent",
				Subsystem: "ingester",
				Name:      "lines_inserted",
				Help:      "Number of lines inserted into the chunker.",
			}, []string{"stream"},
		),
		ChunksFlushed: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "telemetry_agent",
				Subsystem: "ingester",
				Name:      "chunks_flushed",
				Help:      "Total number of chunks flushed by compression and trigger reason.",
			}, []string{"codec", "reason"},
		),
		EncodeErrors: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "telemetry_agent",
				Subsystem: "ingester",
				Name:      "encode_errors",
				Help:      "Total number of errors encountered during chunk encoding and compression.",
			}, []string{"codec"},
		),
		EncodedChunkSize: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "telemetry_agent",
				Subsystem: "ingester",
				Name:      "encoded_chunk_size_bytes",
				Help:      "Size in bytes of encoded chunks ready for transport.",
				Buckets:   []float64{256, 1024, 4096, 16384, 65536, 262144, 1048576},
			}, []string{"codec"},
		),
		ActiveChunks: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "telemetry_agent",
			Subsystem: "ingester",
			Name:      "active_chunks",
			Help:      "Current number of open stream chunks buffered in memory.",
		}),
	}
	reg.MustRegister(
		c.LinesInserted,
		c.ChunksFlushed,
		c.EncodeErrors,
		c.EncodedChunkSize,
	)
	return c
}
