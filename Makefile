.PHONY: run build test db-up db-down web-install web-dev web-build

run:
	go run ./cmd/pulsewatch

build:
	go build -o bin/pulsewatch ./cmd/pulsewatch

test:
	go test ./cmd/... ./internal/...

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build
