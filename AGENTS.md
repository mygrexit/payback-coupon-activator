# Agent instructions

## Never run the program as a smoke test

The program acts on the real payback.de with the owner's cookie file and activates coupons in the owner's account. Start it (binary, `go run`, `docker compose`, `--once`) only when the owner explicitly asks for it. Tests are the check; they never need the live site.

## Check

`make check` runs everything CI runs on a pull request (targets in the [Makefile](Makefile), workflow in [CONTRIBUTING.md](CONTRIBUTING.md#workflow)). Browser tests skip without Chrome/Chromium; install one locally (`CHROME_PATH`) so they run. Where the Chromium sandbox cannot start (containers), set `CI=1` so the tests run without it.

## Exceptions from the owner's conventions

- No `dev` target: running the program acts on the owner's real Payback account (see above).
- The publish workflow keeps the `latest` image tag. Self-hosters (Compose, Unraid Community Applications) pull `latest`; every release also gets `vX.Y.Z` and a commit SHA tag.
- Logs are slog text, not JSON. Self-hosters read them in `docker logs` or the Unraid UI; there is no log pipeline.
