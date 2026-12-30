# Contributing to MiniPilot

A useful bug report includes a minimal reproducer, expected and actual behavior, OS, architecture, MiniPilot version, and DevTools version. Say whether the result came from a protocol stub, the simulator or a physical device.

## Build and test

Use Go 1.22 or newer and Python 3.10 or newer. Run from the repository root. The first Go invocation may download dependencies. These checks work without a WeChat account or a running IDE.

```sh
go build -trimpath -o minipilot .
go mod verify
go test -count=1 ./...
go vet ./...
python -m unittest discover -s scripts
python scripts/privacy.py
```

On Windows, use `go build -trimpath -o minipilot.exe .` and invoke `.\minipilot.exe`. On macOS or Linux use `./minipilot`. For editor integration run `skill install codex` and `skill doctor codex` using that executable.

Format Go files with `gofmt`. For session, concurrency and recovery changes run `go test -race -count=1 ./...` on a host with a supported C compiler.

## Where tests belong

- Keep unit and package integration tests next to the implementation in `*_test.go` files.
- Put cross-process tests in `tests/`. The black-box suite builds the CLI and uses a local WebSocket stub. Run it with `go test -count=1 ./tests`. Use `go test -short ./...` to skip it.
- Put reusable inputs in `testdata/`. Keep AppIDs empty. Copy samples into `.local/` before configuring an authorized test AppID.
- For UI changes, report which cases you verified in DevTools. Include the device profile and any mocked services. Protocol tests alone cannot validate rendering.

## Pull requests

Keep a change focused. Include the commands you ran and a minimal example. Update CLI help, the [agent skill](skills/minipilot/SKILL.md), documentation and packaging lists when adding commands or files. Document any action that could change application state before returning an error.

Review `git diff --cached`. Keep real AppIDs, credentials, private configuration, local paths, raw logs and screenshots out of public issues and commits. Use a private security reporting channel when available for sensitive findings.

See [release checks](docs/release.md) for the packaging process.
