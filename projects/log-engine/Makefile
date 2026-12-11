gen-proto:
	protoc \
      -I api \
      --go_out=api --go_opt=paths=source_relative \
      --go-grpc_out=api --go-grpc_opt=paths=source_relative \
      api/logs.proto
run:
	go run main.go 