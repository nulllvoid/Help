.PHONY: infra-up infra-down migrate build test run-webhook run-worker run-aggregator run-api

infra-up:
	docker compose up -d

infra-down:
	docker compose down

migrate:
	@for f in migrations/*.up.sql; do \
		echo "applying $$f"; \
		psql "$(DATABASE_URL)" -f $$f || exit 1; \
	done

build:
	go build ./...

test:
	go test ./...

run-webhook:
	go run ./cmd/webhook

run-worker:
	go run ./cmd/worker

run-aggregator:
	go run ./cmd/aggregator

run-api:
	go run ./cmd/api
