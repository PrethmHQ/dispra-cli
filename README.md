# dispra

Dispra Cloud CLI, for AI agents (Claude Code, Cursor) and people.

## Build and test

    go build -ldflags "-X main.version=0.1.0" -o dispra .
    go test ./... && go vet ./...

## Agent contract

- `--json` / `--yes` work before or after the subcommand.
- With `--json`: one JSON object per line on stdout; human text on stderr.
- Refusals: `{"status":"refused|action_required|login_required","code","message","action","action_url"}`.
- Exit codes: 0 done, 1 error, 2 the person must act.
- Agent mode (never prompts, never long-polls): `CLAUDECODE=1`, `DISPRA_AGENT=1`, or stdin not a terminal. `--yes` does not turn it on.

## Environment

- `DISPRA_API_URL` - API base, default `https://api.dispralabs.com`. Must be `https` unless the host is `localhost`, `127.0.0.1` or `::1`.
- `DISPRA_AGENT=1` - force agent mode.
