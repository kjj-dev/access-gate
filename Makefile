.PHONY: run test build run-bin

run:
	@set -a; . ./.env && exec go run ./cmd/api

test:
	go test -race ./...

build:
	go build -o bin/accessgate ./cmd/api

run-bin: build
	@set -a; . ./.env && exec ./bin/accessgate