# dcloud

The Dispra Cloud CLI, for people and for AI agents (Claude Code, Cursor). Docs: https://docs.dispralabs.com

## Install

Homebrew (macOS, Linux):

    brew install prethmhq/tap/dcloud

Install script (macOS, Linux):

    curl -fsSL https://dispralabs.com/downloads/dcloud-cli.sh | sh

The script downloads the latest release for your system, checks it against the release's `checksums.txt`, and puts `dcloud` in
`/usr/local/bin` (or `~/.local/bin` when that is not writable). Pin a version with `DCLOUD_VERSION=0.1.0`, or choose the folder
with `DCLOUD_INSTALL_DIR=...`:

    curl -fsSL https://dispralabs.com/downloads/dcloud-cli.sh | DCLOUD_VERSION=0.1.0 sh

Windows: download `dcloud_windows_amd64.zip` (or `_arm64`) from the [latest release](https://github.com/PrethmHQ/dispra-cli/releases/latest)
and put `dcloud.exe` on your `PATH`.

Upgrade with `brew upgrade dcloud`, or run the script again.

## Get started

    dcloud login              # sign in through the browser
    dcloud link               # link this folder to a project and environment
    dcloud status             # the environment's services
    dcloud deploy api --wait  # deploy and follow it until it is live
    dcloud help               # every command

In CI, set `DCLOUD_TOKEN` to a project's developer key instead of signing in.

## Agent contract

- `--json` / `--yes` work before or after the subcommand.
- With `--json`: one JSON object per line on stdout; human text on stderr.
- Refusals: `{"status":"refused|action_required|login_required","code","message","action","action_url"}`.
- Exit codes: 0 done, 1 error, 2 the person must act.
- Agent mode (never prompts, never long-polls): `CLAUDECODE=1`, `DCLOUD_AGENT=1` (or `DISPRA_AGENT=1`), or stdin not a terminal.
  `--yes` does not turn it on.

## Environment

- `DCLOUD_TOKEN` - a project's developer key, used instead of the sign-in (CI).
- `DCLOUD_API_URL` (or `DISPRA_API_URL`) - API base, default `https://api.dispralabs.com`. Must be `https` unless the host is
  `localhost`, `127.0.0.1` or `::1`.
- `DCLOUD_AGENT=1` - force agent mode.

## Build and test

    go build -ldflags "-X main.version=0.1.0" -o dcloud .
    go test ./... && go vet ./...

## Release

Push a tag: `git tag v0.1.0 && git push origin v0.1.0`. The release workflow (GoReleaser) builds every platform, publishes the
GitHub release with `checksums.txt`, and attaches the Homebrew formula (`dcloud.rb`), which [PrethmHQ/homebrew-tap](https://github.com/PrethmHQ/homebrew-tap) copies within 30 minutes (or run its `sync` workflow).
