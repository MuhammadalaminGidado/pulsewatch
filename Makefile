.PHONY: run build test db-up db-down

run:
	go run ./cmd/pulsewatch

build:
	go build -o bin/pulsewatch ./cmd/pulsewatch

test:
	go test ./...

db-up:
	docker compose up -d postgres

db-down:
	docker compose down
