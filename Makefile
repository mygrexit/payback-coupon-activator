# CI runs `make check` (.github/workflows/ci.yml).
.PHONY: setup test lint format check

setup:
	go mod download

test:
	go test -race ./...

lint:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "Run make format on:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

format:
	gofmt -w .

check: lint test
