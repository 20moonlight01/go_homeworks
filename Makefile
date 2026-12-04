ifneq (,$(wildcard ./.env))
    include .env
    export
endif

ifneq (,$(wildcard ./.env.local))
    include .env.local
    export
endif

.PHONY: run migrate migrate-down migrate-status generate test test-integration lint

run:
	go run ./cmd/service

migrate:
	go tool goose -dir ./migrations postgres $(DATABASE_URL) up

migrate-down:
	go tool goose -dir ./migrations postgres $(DATABASE_URL) down

migrate-status:
	go tool goose -dir ./migrations postgres $(DATABASE_URL) status

generate: export PATH := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin):$(PATH)
generate:
	go tool oapi-codegen \
		-generate types,chi-server \
		-package api \
		-o internal/generated/api.gen.go \
		contracts/openapi/trip-service.openapi.yaml
	protoc \
		--go_out=internal/generated --go_opt=paths=source_relative \
		--go-grpc_out=internal/generated --go-grpc_opt=paths=source_relative \
		-I contracts/proto \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto
	go generate ./...

test:
	go test -race -cover ./...

test-integration:
	go test -tags=integration -race -v ./internal/repository/... ./internal/consumer/...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run