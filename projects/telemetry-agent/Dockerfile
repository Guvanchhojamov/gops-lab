FROM golang:1.26-alpine AS builder
WORKDIR /workspace

COPY go.work go.work.sum* ./
COPY projects/log-engine/go.mod projects/log-engine/go.sum* ./projects/log-engine/
COPY projects/telemetry-agent/go.mod projects/telemetry-agent/go.sum* ./projects/telemetry-agent/
COPY projects/devops-cli/go.mod projects/devops-cli/go.sum* ./projects/devops-cli/
COPY projects/k8s-operator/go.mod projects/k8s-operator/go.sum* ./projects/k8s-operator/

WORKDIR /workspace/projects/telemetry-agent
RUN GOWORK=/workspace/go.work go mod download

WORKDIR /workspace
COPY . .

WORKDIR /workspace/projects/telemetry-agent
RUN GOWORK=/workspace/go.work CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/telemetry-agent .

FROM alpine:3.21
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /out/telemetry-agent /app/telemetry-agent

USER 10001
ENTRYPOINT ["/app/telemetry-agent"]