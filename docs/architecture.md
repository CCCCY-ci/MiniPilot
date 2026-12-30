# Architecture

[Quick start](../README.md) · [Validation results](validation.md) · [Initial investigation](research.md)

MiniPilot ships as a Go executable with embedded skill files. It talks directly to the local DevTools HTTP service and Automation WebSocket. The user owns the IDE lifecycle.

```text
main.go
  └─ cli ─┬─ devtools ── HTTP service and authorized device operations
          ├─ session ─── ipc ── local daemon
          │                └── automation
          └─ automation ─┬─ WebSocket
                         ├─ snapshot
                         ├─ fixture
                         └─ report
```

## Request lifecycle

1. `internal/cli/cli.go` selects the command. `automation/batch.go` validates the plan. `cli/outputs.go` checks destinations before actions.
2. The default path uses `session/session.go` to contact a local daemon. `session/daemon.go` serializes work per automation port. Windows uses a named pipe restricted to the current user SID. Other systems use a Unix socket in a private user cache directory.
3. Direct calls use `Client.Execute`. The daemon and optional stdio MCP use `Client.RemoteStep`. Both paths dispatch through `automation/actions.go`. Remote steps return image data to the caller, which controls file writes. Acknowledgements prevent a later step from proceeding after a failed local write.
4. The client owns page references, trace history, and transport state. One absolute deadline covers queuing, connection and the whole plan. Polling only repeats observations. Failed actions stop the batch without rollback. After a lost reply, inspect state before deciding whether to repeat an action.

## Package map

| Location | Responsibility |
| --- | --- |
| `internal/cli` | Flags, JSONL, preflight, project commands, device matrices, stdio MCP |
| `internal/session` | Reuse, acknowledgements, idle exit, bounded recovery and backoff |
| `internal/automation` | WebSocket requests, references, actions, waits, checks and evidence |
| `internal/devtools` | IDE discovery, project paths, HTTP, device and theme services |
| `internal/ipc` | User-local transport and platform-specific process handling |
| `internal/snapshot` | WXML traversal, text normalization and tree structure |
| `internal/fixture` | Temporary HTTP server, route selection, counts and cleanup |
| `internal/visual` | PNG decoding, pixel comparison and difference marking |
| `internal/report` | Step progress and Markdown or JSON output |
| `internal/resources` | Process memory and handle samples on Windows |
| `internal/installer` | Skill staging, installation, verification, backup and rollback |
| `internal/buildinfo` | Version shared by the CLI, daemon, installer and MCP |
| `skills/embed.go` | Explicit list of embedded skill assets |

## Safety and performance

A broken transport is discarded. Only a narrow set of standalone observations can reconnect once. See [recovery rules](commands.md#sessions-and-recovery). References expire when the page, element or connection changes. Prefer a unique ID, take a fresh snapshot after navigation and inspect scoped WXML if tree alignment fails.

The default idle lifetime is 10 minutes. Each WebSocket frame is limited to 16 MiB. The client keeps the latest snapshot, bounds diagnostic history and avoids a remote query per node. Continuous log following uses its own connection. A healthy batch or session should need one handshake for multiple commands.

Measure startup, connection reuse, parsing, allocations and IDE memory separately. A local protocol stub can verify retry behavior without proving IDE stability. Use a disposable counter project for clicks, input, scrolling and stale-reference tests. For sustained runs, sample at least 100 rounds, report P95, and check memory after idle time. Separate client and IDE process measurements.

Page data, input and logs can be sensitive. Only collect the evidence you need. Confirm authorization before irreversible actions such as payments or submissions.

See [Contributing](../CONTRIBUTING.md) for test placement and commands.
