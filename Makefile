# The same targets run locally and in CI (.github/workflows/ci.yml).
.PHONY: setup test lint format check

setup:
	go mod download

# Browser tests run when Chrome/Chromium is installed (CHROME_PATH or PATH).
test:
	go test -race ./...

lint:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "Run make format on:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

format:
	gofmt -w .

check: lint test
