VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BIN     := bin/sendeplan
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build web gen check test dev image dist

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

# Release archives in dist/: the binary with the UI for Linux on amd64,
# arm64 and armv7 (a Raspberry Pi, most NAS), README and LICENSE, and the
# checksums. The release workflow runs this for a tag.
DIST_TARGETS := linux/amd64 linux/arm64 linux/arm/7
dist: web
	rm -rf dist && mkdir dist
	set -e; for t in $(DIST_TARGETS); do \
	  os=$${t%%/*}; rest=$${t#*/}; arch=$${rest%%/*}; arm=; \
	  if [ "$$arch" = arm ]; then arm=$${rest#*/}; fi; \
	  name=sendeplan_$(VERSION:v%=%)_$${os}_$${arch}$${arm:+v$$arm}; \
	  mkdir dist/$$name; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch GOARM=$$arm go build -tags webui -trimpath \
	    -ldflags "$(LDFLAGS)" -o dist/$$name/sendeplan ./cmd/sendeplan; \
	  cp LICENSE README.md dist/$$name/; \
	  tar -C dist -czf dist/$$name.tar.gz $$name; rm -r dist/$$name; \
	done
	cd dist && sha256sum *.tar.gz > checksums.txt
