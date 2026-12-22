.PHONY: build generate test
build:
	go build -trimpath -o bin/presence ./cmd/presence
generate:
	for module in account attendance report; do sqlc generate -f internal/$$module/sqlc.yaml || exit 1; done
test:
	go test ./...
