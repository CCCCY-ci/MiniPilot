# Device profiles, themes and MCP

[Quick start](../README.md) · [CLI reference](commands.md)

## Device controls

```sh
minipilot device PROJECT
minipilot device PROJECT "iPhone 15"
minipilot theme PROJECT dark
minipilot theme PROJECT light
```

These experimental commands use the authorized local DevTools `/mcp` endpoint directly. They do not start the MiniPilot MCP server. Redirects are disabled. The port comes from `-ide`, then `MINIPILOT_MCP_PORT`, then IDE discovery.

The client reads `MINIPILOT_MCP_TOKEN` or `WECHAT_DEVTOOLS_CLI_TOKEN` from the process environment. Alternatively set `MINIPILOT_MCP_CONFIG` to the absolute path of an existing JSON configuration. Only the token in `mcpServers.wechat-devtools.args` is parsed. MiniPilot never executes the configured command. Keep credentials out of repositories, command lines and reports.

Record the initial model and theme. Even reading the device list can replace the automation connection. After a change, wait for a readable page, confirm with `system`, and refresh element references. Restore the original settings when finished.

## Device matrix

```sh
minipilot device PROJECT
minipilot -timeout 180s matrix PROJECT case.json results-01 "iPhone 12/13 (Pro)" "iPhone 12/13 mini"
```

Use exact `name` values from `device`. A matrix accepts the same [JSON steps](acceptance.md) as `run`, with 1–32 rounds including repeated models. It validates the case and device list, opens automation once, and uses a separate WebSocket per round to verify the runtime model and viewport. Use an isolated project and avoid concurrent clients. Device changes can reload the page.

Choose a new output directory with an existing parent. Each numbered round directory contains `report.md`, images renamed by step and action, and a `failure` directory when evidence is available. The top-level `matrix.json` lists status, viewport, duration, assertion count, end-of-round Go heap samples and restoration status. Garbage collection affects `heapBytes`. Use process metrics to evaluate private memory.

The first failure stops execution and marks remaining rounds skipped. The timeout covers all rounds. MiniPilot may spend up to 30 additional seconds restoring and verifying the original model. Unconfirmed restoration returns a nonzero exit status. Check the model manually after forced termination. Restoring a model does not roll back application data or page state.

For slow startup, wait for pending requests to finish before installing strict fixtures. A step such as `["wait","--data","loading","false"]` uses the remaining command budget.

## Stdio MCP

Use the CLI and skill for local agents. For clients that discover tools or consume inline PNGs, configure the executable as `minipilot` and supply arguments such as `["-timeout","45s","mcp","/absolute/project/path"]`. This optional server communicates over stdin and stdout without opening a listening port. It does not register itself.

| Configuration | Available tools |
| --- | --- |
| No project | `minipilot_page`, `minipilot_snapshot`, `minipilot_screenshot`, `minipilot_run` |
| Fixed project | The above plus `minipilot_open`, `minipilot_device`, `minipilot_theme` |

Project operations use the fixed path. Page actions use the automation port selected by `-port` (default 9420). Confirm the page before acting and avoid driving one simulator simultaneously from MCP and the CLI.

`minipilot_run` accepts a `steps` array with up to 64 commands. File operations, mocks, storage and continuous following are unavailable. Pass a `targets` array to the screenshot tool for inline annotations. Use the CLI for batch reports, failure evidence and local HTTP fixtures.
