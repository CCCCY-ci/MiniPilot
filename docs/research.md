# Initial DevTools investigation

[Architecture](architecture.md) · [Validation results](validation.md)

These notes describe a local inspection on Windows, 2026-12-28, with WeChat DevTools 2.02.2612010. No project actions were performed during the initial inspection. The implementation may differ in other IDE versions.

## Observed entry points

Paths are relative to the IDE installation. Here `unpacked` means `resources/app.asar.unpacked`.

| Entry | Observation |
| --- | --- |
| `cli.bat` | Sets `ELECTRON_RUN_AS_NODE=1` and launches Electron with `unpacked/js/common/cli/index.js`. This entry manages .ide ports, HTTP and WebSocket calls, including AUTO and AGENT_START |
| `wechatide.cmd` | Starts Electron in Node mode with the adjacent `skill-index.js` |
| `skill-index.js` | Checks local `/mcp/heartbeat`, initializes MCP, calls tools and deletes sessions. The 3-second heartbeat and 30-second POST abort timers apply to individual requests |
| `unpacked/wechatide-skill/wechatide-tools/references/tools.yaml` | Listed 53 entries including cloud operations. Actual availability depends on the authorized session |
| `unpacked/wechatide-skill/skills/` | Documents automation, debugging, simulator and compiler operations |
| `miniprogram-automator` 0.13.0 | Launcher, MiniProgram and Element modules support connecting to an enabled automation endpoint, version checks, screenshots, logs, element lookup and touch |

## Proposed comparison

Use a fixed local project and simulator profile. Keep authorized IDE credentials separate from CLI options. Compare individual client invocations with a persistent MCP connection. Measure 60 seconds of baseline, 30 rounds of page reads, element queries, screenshots and error collection, then 5 minutes idle. Record success rate, timeouts, median and P95 latency, process counts, peak private memory and post-idle retention separately for clients, IDE and renderers.

Use a counter to detect duplicate clicks. After a lost reply, inspect state before retrying. Invalidate references after navigation. Inject a test exception and check whether logs identify the action. Evaluate the cost of connection setup, output size and failure isolation separately.

This was a proposed experiment. The [recorded tests](validation.md) do not establish a head-to-head performance advantage over the official CLI.

## Process sample

The 31 related processes had about 4,432 MiB of private committed memory. The 12 processes with .js in their command line accounted for about 1,769 MiB. Ten renderers accounted for about 1,328 MiB. No process matched the common/cli entry. Command-line grouping alone cannot establish a memory leak, resident memory, or the cause of earlier failures.
