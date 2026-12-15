# Agent instructions

## Never run the program as a smoke test

The program acts on the real payback.de with the owner's cookie file and activates coupons in the owner's account. Start it (binary, `go run`, `docker compose`, `--once`) only when the owner explicitly asks for it. Tests are the check; they never need the live site.

## Check

The check is the command list in [CONTRIBUTING.md](CONTRIBUTING.md#workflow) (step 3); CI runs the same on every pull request.
