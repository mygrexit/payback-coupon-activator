# Agent instructions

## Never run the program against payback.de

The program acts on the real payback.de with the owner's cookie file and activates coupons in the owner's account. Start it (binary, `go run`, `docker compose`, `--once`) only when the owner explicitly asks for it. Tests are the check; they never need the live site. The smoke test (`cmd/payback-coupons/smoke_test.go`) is the one exception: it runs the built binary with a clean environment against the local fake in `internal/paybacktest`.

## Check

`make check` runs the Go job CI runs on a pull request; the multi-arch image build runs only in CI. Browser tests need Chrome/Chromium, see [CONTRIBUTING.md](CONTRIBUTING.md#workflow) step 3.

## Exceptions from the owner's conventions

- No `dev` target: running the program acts on the owner's real Payback account (see above).
- The publish workflow keeps the `latest` image tag. Self-hosters (Compose, Unraid Community Applications) pull `latest`; every release also gets `vX.Y.Z` and a commit SHA tag.
- Logs are slog text, not JSON. Self-hosters read them in `docker logs` or the Unraid UI; there is no log pipeline.
