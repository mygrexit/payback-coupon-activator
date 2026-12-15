# Contributing

Thanks for helping out! Bug reports, fixes for changed payback.de selectors and small improvements are all welcome.

## Never share account data

The cookie file gives full access to a PAYBACK account. **Never** post any of the following in issues, pull requests or commits:

- `cookies.json` or parts of it
- `debug.png` screenshots
- logs or HTML that show your name, card number, points or coupons

If you need to show the page structure, cut it down to the relevant elements and remove personal data first.

## Workflow

1. Fork the repository and create a branch from `main`.
2. Make your change. Keep pull requests small and focused on one thing.
3. Run the checks locally with `make check` (the same as CI's Go job; the Docker build runs only in CI). Browser tests run only if Chrome/Chromium is installed (`CHROME_PATH` or `PATH`); where the Chromium sandbox cannot start (containers), set `CI=1`. `make format` fixes formatting.
4. Add an entry under *Unreleased* in [CHANGELOG.md](CHANGELOG.md) if users will notice the change.
5. Open a pull request against `main`. CI runs the tests and a Docker build for amd64 and arm64. A PR can only be merged once CI passes.

## Where things are

- Every payback.de-specific selector is in `internal/activator/selectors.go`. If Payback changes the website, that is usually the only file that needs an update; also update the fake page in `internal/paybacktest`, which names the source of each behaviour it copies.
- Configuration is read in `internal/config`. New environment variables also need an entry in the README table and in `.env.example`.
- Scheduling lives in `internal/scheduler` and must stay DST-safe. Please add test cases for daylight saving changes when you touch it.

## Error classes and what prevents them

| Class | What goes wrong | Prevented by | Enforced by |
|---|---|---|---|
| Secrets in logs, errors or notifications | the notify URL, cookie values or tokens end up in logs or issue reports | config is logged only through `Config.LogValue`; errors name variables, never values; notify errors pass through `redact` | `TestErrorsAndLogValueDoNotLeakSecrets`, `TestParseErrorsDoNotLeakValues`, `TestRedact`, `TestInvalidURLErrorIsRedacted` |
| A working session lost after a failed run | the cookie file is overwritten with a logged-out jar | cookies are saved only after the coupon page was recognized | `TestRunErrors` |
| Runs that hang | a slow page or notification service blocks the daemon forever | every browser run and page load has a time limit (`RunTimeout`, `PageTimeout`); notifications have `sendTimeout` | `TestRunTimeLimit` (`RunTimeout`), `TestRunErrors` "unknown page" (`PageTimeout`); `sendTimeout` has no test |
| Missed or doubled runs at DST changes | a run is skipped or happens twice | next run is computed from wall-clock times in the configured zone | `internal/scheduler` tests |
| Selector drift | a payback.de change needs edits all over the code | every site-specific selector lives in `internal/activator/selectors.go` | review |

## Ground rules for the browser automation

This tool must never type passwords, solve CAPTCHAs or work around bot checks. Pull requests that add such behaviour will not be merged. When a person is needed, the tool stops and notifies the user.

## Releases

Maintainers merge into `main`, which publishes the `latest` image. Releases are tagged as `vX.Y.Z` and publish a matching image tag.
