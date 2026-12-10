.PHONY: build build-web build-go test dev clean docker-up docker-obs

build: build-web build-go

build-web:
	cd web && pnpm install && pnpm build

build-go:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/pinglantern ./cmd/pinglantern

test:
	go vet ./...
	go test -race ./...
	cd web && pnpm typecheck

dev:
	PINGLANTERN_ALLOW_PRIVATE_IPS=true PINGLANTERN_ADMIN_PASSWORD=dev go run ./cmd/pinglantern serve

docker-up:
	docker compose up -d --build

docker-obs:
	docker compose --profile observability up -d --build

clean:
	rm -rf bin/ web/dist/
