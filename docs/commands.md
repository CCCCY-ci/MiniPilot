# MiniPilot CLI reference

[Quick start](../README.md) · [Acceptance testing](acceptance.md) · [Devices and MCP](devices.md)

```text
minipilot [global flags] COMMAND [arguments]
```

Put global flags before the command. Results are JSON Lines on stdout. Errors go to stderr and produce a nonzero exit status. Quote selectors and references starting with `#` or `@` in PowerShell.

| Flag | Default | Purpose |
| --- | --- | --- |
| `-ide PORT` | Discover on Windows | DevTools HTTP service port |
| `-port PORT` | 9420 | Automation WebSocket and local session |
| `-timeout DURATION` | 20s | One deadline including the entire batch |
| `-idle DURATION` | 10m | Idle lifetime when creating a session |
| `-direct` | Off | One connection per invocation, no saved references or diff baseline across commands |
| `-report FILE` | Off | Markdown or JSON report for `run` |
| `-on-failure DIR` | Off | Attempt to collect evidence for a failed step |

## Inspect and interact

Check `page` first. The following example assumes the [counter demo](../testdata/demo) is open.

```powershell
$s = minipilot snapshot | ConvertFrom-Json
$button = $s.nodes | Where-Object selector -eq '#add'
minipilot click $button.ref
minipilot snapshot --diff
```

A target can be a CSS selector, a full reference from the latest snapshot, or an exact role and label such as `'@button:Add'`. Role matching ignores hidden nodes and rejects ambiguous matches. Prefer a unique selector in reusable scripts. Take a fresh snapshot after navigation, replacement, or reconnection. Never guess a reference.

| Command | Effect |
| --- | --- |
| `page`, `pages`, `data`, `system` | Read current page metadata, the page stack, page data, or system information |
| `snapshot` | Return the page and compact nodes, including references for eligible elements inside components |
| `snapshot --diff` | Apply returned changes by index, then truncate to `length`. A new page or missing baseline returns the full list |
| `snapshot --stable [--diff]` | Wait for about 500 ms of semantic stability and reuse the last read |
| `snapshot SELECTOR` | Read outer WXML for one element when a full tree is unnecessary or unavailable |
| `click TARGET`, `fill TARGET TEXT` | Tap or enter text, then verify the resulting state |
| `viewport TARGET`, `reveal TARGET` | Check viewport intersection or scroll the page and check again |
| `scroll TARGET Y` | Set a scroll-view's absolute vertical position |
| `navigate /PATH`, `redirect /PATH`, `relaunch /PATH` | Push, replace, or restart at a page |
| `tab /PATH`, `back` | Switch tabs without a query or fragment, or go back |
| `wait TARGET` | Wait for existence. A matching element may still be obscured |
| `screenshot FILE` | Write a new screenshot, refusing to overwrite files |
| `run FILE` | Execute up to 1,000 steps from a UTF-8 JSON file of at most 1 MiB. Stop on the first failure without rollback |

For measured boxes, annotated screenshots, gestures and conditions, see [acceptance testing](acceptance.md).

Full snapshots support up to 4,096 nodes, 32 top-level roots, 2 MiB per root, 64 custom components, and 12 levels of nesting. Element enumeration must agree with WXML traversal. If they diverge, inspect a narrower selector. References for elements without IDs recheck component path, element identity, tag and text. Duplicate IDs and empty layout containers may have no reference.

## Diagnostics

Start tracing before the action. This sequence changes the demo counter.

```sh
minipilot page
minipilot trace start
minipilot click '#add'
minipilot snapshot --diff
minipilot console
minipilot network --failed
minipilot errors
minipilot trace stop
```

Tracing requires `App.CDPEnable`. It starts disabled. `trace start` resets prior records, `trace clear` clears them, and `trace stop` stops collection and clears the buffer. The background reader retains the latest 128 console and network records together. Check `evicted` for dropped entries. After disconnection or idle exit, start a new trace.

`network` shows request summaries. `--failed` selects transport failures and HTTP status codes of 400 or higher. A missing status can mean an unfinished request. Summaries retain ID, method, host, path, status and failure flags. They omit headers, query strings, fragments and bodies. Paths and console messages can still contain sensitive data.

`errors` combines console errors, runtime exceptions and failed requests. The same event may appear twice. Check a business outcome before trusting an empty error list. With `-direct`, collect and read diagnostics inside one batch. `console --follow` uses a dedicated direct connection for raw logs and cannot run inside a batch.

## Sessions and recovery

A local process starts on demand for each automation port and serializes requests. `start` prewarms it, `status` reports the PID, version, connection and RPC counts, and `stop` releases the session without closing the IDE project.

On a stale connection, a standalone `page`, `system` or plain `snapshot` can reconnect once within the original deadline. This requires no output yet, no trace reader, and over 250 ms remaining. Batches, diffs, clicks, input and submissions are never replayed automatically. Verify state after timeouts.

Three consecutive connection or transport failures pause session requests for 10 seconds. A read-only page probe must succeed before actions resume. Inspect `consecutiveFailures`, `recoveries` and `retryAfterMs` in `status`. These counters belong to the session process. Direct calls, device matrices and stdio MCP have separate connection lifetimes.

## Windows resource monitoring

```powershell
minipilot resources
minipilot resources --detail
python scripts/soak.py pages/index soak.json --seconds 180
```

Resource sampling works independently of automation. It aggregates private memory, handles and process counts across all matching IDE processes, including other projects. Match your MiniPilot session by PID. The sampler excludes itself. `--detail` lists `ideProcesses` with PID, `privateKiB`, `workingKiB` and handles. Check for process turnover before interpreting changes.

The read-only soak test requires an open automation project with no existing MiniPilot session on the port. It loops over `page`, `snapshot --diff` and `system` and samples about every 5 seconds. Choose a new report path. Use `--exe` to select the binary. The optional `--ide-limit-mib` and `--pilot-limit-mib` stop the test and save a report on excess private memory, leaving DevTools running.

If IDE private memory rises over three full intervals (about 15 seconds) by at least 64 MiB, the script emits `throttle` and pauses 500 ms after each round. It emits `resume` when the net change is zero or negative. Both events appear on stderr and in the report. Set `--growth-mib 0` to disable pacing. These controls apply only to the script.
