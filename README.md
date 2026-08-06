## This repo contains simple dev tools projects.
```
┌────────────────────────────────────────────────────────────────────────┐
│                        GO-DEVOPS-LAB MONOREPO                          │
├─────────────────┬──────────────────┬─────────────────┬─────────────────┤
│ 1. devops-cli   │ 2. k8s-operator  │ 3. telemetry    │ 4. pipeline     │
│  (CLI, SSH,     │  (Client-Go,     │  (Exporter,     │  (CI Runner,    │
│  Docker SDK,    │   Kubebuilder,   │   Log Tailing,  │   Canary        │
│  Vault, Git)    │   CRDs)          │   Health Probes)│   Deployments)  │
└─────────────────┴──────────────────┴─────────────────┴─────────────────┘
```

## Directory Map
```
go-devops-lab/
├── go.work                   # Go workspace file (manages internal dependencies)
├── README.md                 # overview & instructions
├── Makefile
│
├── projects/
│   ├── devops-cli/           # Project 1: Cobra CLI, SSH, Docker, Git, Secrets
│   │   ├── main.go
│   │   ├── go.mod
│   │   ├── cmd/
│   │   └── pkg/              # Reusable logic (docker client, ssh runner, etc.)
│   │
│   ├── k8s-operator/         # Project 2: Kubernetes Client-Go & Custom Operators
│   │   ├── main.go
│   │   ├── go.mod
│   │   ├── api/              # CRD definitions
│   │   └── controllers/      # Reconciliation loops
│   │
│   ├── telemetry-agent/      # Project 3: Observability, Metrics & Log Pipelines
│   │   ├── main.go
│   │   ├── go.mod
│   │   └── collector/
│   │
│   └── deploy-engine/        # Project 4: CI/CD Pipelines & Canary Deployments
│       ├── main.go
│       └── go.mod
│
└── deploy/                   # Dockerfiles, Kind/K8s manifests for testing
    ├── docker-compose.yaml
    └── k8s-dev-cluster.yaml
```
