VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BIN     := bin/sendeplan
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build web gen check test dev image

# The binary with the UI inside.
build: web
	CGO_ENABLED=0 go build -tags webui -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/sendeplan

web:
	cd web && { [ -d node_modules ] || npm ci; } && npm run build

# After changing proto/: regenerate Go and TypeScript (committed).
gen:
	buf lint
	buf generate

check:
	test -z "$$(gofmt -l cmd internal web/*.go)"
	go vet ./...
	go test ./...
	buf lint
	cd web && npm run check && npm run lint

test:
	go test ./...

# API and feeds on 127.0.0.1:8080 (admin / dev-password); the UI with
# hot reload: cd web && npm run dev (proxies to it).
dev:
	SENDEPLAN_DATA=data SENDEPLAN_LISTEN=127.0.0.1:8080 SENDEPLAN_ADMIN_PASSWORD=dev-password go run ./cmd/sendeplan

image:
	docker build --build-arg VERSION=$(VERSION) -t sendeplan:$(VERSION) .
