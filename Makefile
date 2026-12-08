VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: run seed test vet build tidy
tidy:   ## first-time setup: fetch dependencies and write go.sum
	go mod tidy
run:    ## run locally (loads .env if present)
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/server
seed:   ## insert sample data into an empty database
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/server seed
test:
	go test -race ./...
vet:
	go vet ./...
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/server ./cmd/server
