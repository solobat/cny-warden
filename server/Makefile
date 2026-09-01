.PHONY: build run test fmt clean

build:
	mkdir -p build
	go build -o build/cny-warden-api ./cmd/cny-warden-api

run:
	./scripts/run-local.sh

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

clean:
	go clean
