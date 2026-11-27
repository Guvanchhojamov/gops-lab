## This repo contains simple dev tools projects.
```
┌────────────────────────────────────────────────────────────────────────┐
│                        GOPS-LAB                                        │
├─────────────────┬──────────────────┬─────────────────┬─────────────────┤
│ 1. devops-cli   │ 2. telemetry     │ 3. k8s-operator │ 4. log-engine   │
│  (Cobra, SSH,   │  (Log Chunking,  │  (Kubebuilder,  │  (gRPC Streams, │
│  Config Parser, │   Prometheus,    │   CRDs,         │   Object Storage│
│  Remote Exec)   │   Buffer Pools)  │   Loki Reconcile│   Query Engine) │
└─────────────────┴──────────────────┴─────────────────┴─────────────────┘
```

## Map
```
gops-lab/
├── go.work                   # Go workspace file
├── README.md                 
├── Makefile                  # Build, test, and kind/k8s cluster automation
│
├── projects/
│   ├── devops-cli/           # Project 1: Cobra CLI, Config Parsing, SSH Remote Exec
│   │   ├── main.go
│   │   ├── go.mod
│   │   ├── cmd/              # Cobra commands (version, env, clean, ssh)
│   │   └── pkg/              # SSH runner & streaming execution helpers
│   │
│   ├── telemetry-agent/      # Project 2: Log Chunking, Buffers & Prometheus Exporter
│   │   ├── main.go           # High-throughput log collector (Promtail/Alloy style)
│   │   ├── go.mod
│   │   ├── ingester/         # Chunking, compression (snappy/gzip), sync.Pool memory tuning
│   │   └── metrics/          # Prometheus `client_golang` metrics instrumentation
│   │
│   ├── k8s-operator/         # Project 3: Client-Go, Kubebuilder & CRD Controller
│   │   ├── main.go           # K8s operator binary entrypoint
│   │   ├── go.mod
│   │   ├── api/v1alpha1/     # CRD schemas (LogStack / LokiStack Custom Resources)
│   │   └── controllers/      # Reconcile() loops managing StatefulSets, ConfigMaps & Services
│   │
│   └── log-engine/           # Project 4: Distributed Storage & gRPC Query Engine
│       ├── main.go           # Storage engine node (Loki Ingester/Querier style)
│       ├── go.mod
│       ├── proto/            # Protobuf / gRPC log stream definitions
│       └── storage/          # Object storage backend (S3/MinIO interface)
│
└── deploy/                   # Local dev environment
    ├── docker-compose.yaml   
    └── k8s-dev-cluster.yaml  # Kind / Minikube configuration for testing the Operator
```
