# MiniPilot

[![CI](https://github.com/CCCCY-ci/MiniPilot/actions/workflows/ci.yml/badge.svg)](https://github.com/CCCCY-ci/MiniPilot/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/CCCCY-ci/MiniPilot?label=release)](https://github.com/CCCCY-ci/MiniPilot/releases/latest) [![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Give your coding agent control of the WeChat Mini Program simulator.** MiniPilot lets Codex, Claude Code, and Cursor inspect a running page, interact with it, and return screenshots and test results.

[Download](#install) · [Run a test](#run-a-test) · [CLI reference](docs/commands.md) · [Agent skill](skills/minipilot/SKILL.md)

```sh
# With the bundled counter demo open on its initial page
minipilot snapshot
minipilot fill '#name' Agent
minipilot click '#add'
minipilot wait --text '#count' '1 Agent'
minipilot capture raw.png checked.png '#count' '#add'
```

One screenshot request produces two files. `raw.png` shows the simulator as rendered. `checked.png` marks the counter and button on that same frame.

## Install

### Let your agent install MiniPilot

Copy this prompt into an agent with terminal and download access on the machine where you want to run MiniPilot.

```text
Install MiniPilot for me from https://github.com/CCCCY-ci/MiniPilot/releases/latest.

1. Detect my OS and CPU architecture. Download the matching binary archive
   and the file ending in -SHA256SUMS.txt from the same release. Verify
   the archive's SHA-256 before extraction. Stop if verification fails.
2. Extract into a fresh directory. Use the executable in minipilot/bin
   (minipilot.exe on Windows, minipilot elsewhere) and run its version command.
3. If you are Codex, Claude Code, or Cursor, use codex, claude, or cursor
   respectively as TARGET. Run the extracted executable with these arguments:
     skill install TARGET
     skill doctor TARGET
   Confirm that "matches" is true. Ask before replacing an existing skill.
4. For any other agent, keep the CLI in a user-local directory and tell me
   its full path. Skip skill installation.
5. Report the version, installation path, and verification result.
   Leave my projects, global PATH, and MCP settings unchanged.
```

After a successful skill install, start a new agent session and [try a simulator task](#try-it-in-codex). Other agents can invoke the CLI by its full path.

### Install manually

Download the archive for the machine running MiniPilot. Extract it into its own directory. Each archive includes the CLI, agent skill, sample projects, and documentation.

| Platform | x64 | ARM64 |
| --- | --- | --- |
| Windows | [windows-amd64.zip](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-windows-amd64.zip) | [windows-arm64.zip](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-windows-arm64.zip) |
| macOS | [darwin-amd64.tar.gz](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-darwin-amd64.tar.gz) | [darwin-arm64.tar.gz](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-darwin-arm64.tar.gz) |
| Linux | [linux-amd64.tar.gz](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-linux-amd64.tar.gz) | [linux-arm64.tar.gz](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-linux-arm64.tar.gz) |

[SHA-256 checksums](https://github.com/CCCCY-ci/MiniPilot/releases/download/v0.0.1/MiniPilot-0.0.1-SHA256SUMS.txt) · [Build from source](CONTRIBUTING.md)

**Simulator support.** The main workflows were tested with WeChat DevTools 2.02.2612010 on Windows x64. Other targets have CLI builds. Simulator operations require a compatible local DevTools instance. On Linux, use offline commands such as `diff` and `skill` when no compatible IDE is available. Automatic IDE launch and process monitoring are Windows-only.

### Connect your agent

From the extracted directory, run the commands for your shell. The PATH change lasts for this shell only.

**PowerShell**

```powershell
$env:Path = "$PWD\minipilot\bin;" + $env:Path
minipilot skill install codex
minipilot skill doctor codex
```

**macOS and Linux**

```sh
export PATH="$PWD/minipilot/bin:$PATH"
minipilot skill install codex
minipilot skill doctor codex
```

Use `claude` or `cursor` in place of `codex` for the other supported agents. When `matches` is true, start a new agent session. The installer copies both the skill and the executable. No global MCP registration is required.

### Try it in Codex

Sign in to WeChat DevTools, enable its service port, and open a disposable test project. Give Codex a task with an observable outcome.

> Use MiniPilot to test the search page. Enter a query with no matches, check the empty state, and return a screenshot and a Markdown report. Stop if the app asks you to sign in.

## Run a test

Copy [the counter demo](testdata/demo) to a local directory. Set an authorized test AppID in the copy's `project.config.json`. From the extracted archive or repository root, run the following commands with the path to that copy.

```sh
minipilot doctor
minipilot -timeout 45s open "/path/to/demo"
minipilot -port 9420 page
minipilot -port 9420 -timeout 45s -report result.md -on-failure evidence run testdata/acceptance.json
```

Replace `9420` with the returned `autoPort`. If IDE discovery fails, put `-ide PORT` before `doctor` and `open` using the IDE's HTTP service port.

The [test](testdata/acceptance.json) starts at zero, types `Agent`, taps **Add** once, and checks for `1 Agent`. Open `result.md` to review six assertions and `acceptance.png` to inspect the result. On a failed step, look in `evidence/`. Reset the counter and move old outputs before repeating the run.

## Choose a workflow

| Goal | Start here |
| --- | --- |
| Inspect a page with fewer repeated reads | [Stable snapshots and diffs](docs/commands.md#inspect-and-interact) |
| Reproduce a slow or failed request | [Local HTTP fixtures](docs/acceptance.md#local-http-fixtures) |
| Catch clipped or overlapping controls | [Layout assertions](docs/acceptance.md#layout-and-screenshots) |
| Compare multiple simulator sizes | [Device matrix](docs/devices.md#device-matrix) |
| Give a client inline PNGs | [Optional stdio MCP](docs/devices.md#stdio-mcp) |
| Investigate timeouts or memory growth | [Diagnostics](docs/commands.md#diagnostics) · [Measurements](docs/validation.md) |

MiniPilot reuses a local connection across commands. After a timeout, inspect `status` and `page` before repeating an action. A click may already have reached the app. Only run trusted scripts and review screenshots and logs before sharing them.

To upgrade, stop your own sessions with `minipilot stop`, then run `minipilot skill update codex` from the new package and check `skill doctor codex`. Keep the reported backup until the installation is verified.

[Architecture](docs/architecture.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)

MiniPilot is an independent project unaffiliated with WeChat.
