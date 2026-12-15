run:
	STORAGE_TYPE=s3 go run main.go

gen-proto:
	protoc \
      -I api \
      --go_out=api --go_opt=paths=source_relative \
      --go-grpc_out=api --go-grpc_opt=paths=source_relative \
      api/logs.proto

up-s3:
	docker run -d \
      --name minio-log-engine-storage \
      -p 9000:9000 \
      -p 9001:9001 \
      -v "$(HOME)/minio-data:/data" \
      -e "MINIO_ROOT_USER=minioadmin" \
      -e "MINIO_ROOT_PASSWORD=minioadmin" \
      derklaro/minio:RELEASE.2025-10-15T17-29-55Z server /data --console-address ":9001"