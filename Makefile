.PHONY: build generate test
build:
	go build -trimpath -ldflags "-X main.version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o bin/presence ./cmd/presence
generate:
	for module in account attendance report; do sqlc generate -f internal/$$module/sqlc.yaml || exit 1; done
test:
	go test ./...
