.PHONY: run backend-user backend-order backend-public test build docker-up docker-down

CONFIG ?= configs/gateway.yaml

run:
	go run ./cmd/gateway -config $(CONFIG)

backend-user:
	go run ./cmd/backend -addr :9001 -name user-service

backend-order:
	go run ./cmd/backend -addr :9002 -name order-service

backend-public:
	go run ./cmd/backend -addr :9003 -name public-service

test:
	go test ./...

build:
	mkdir -p bin
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/backend ./cmd/backend

docker-up:
	docker compose up --build

docker-down:
	docker compose down
