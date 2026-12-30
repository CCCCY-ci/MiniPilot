---
name: minipilot
description: Use MiniPilot to operate the WeChat Mini Program simulator, inspect rendered pages, reproduce bugs and run acceptance checks in WeChat DevTools. Use for simulator interaction, screenshots, runtime diagnostics and regression testing.
---

# MiniPilot

Use the bundled bin/minipilot.exe on Windows or bin/minipilot on macOS or Linux relative to this skill if present. Check version and skill doctor AGENT (codex, claude or cursor) if commands differ. Otherwise locate minipilot on PATH or the built binary in the MiniPilot checkout. In PowerShell invoke an absolute path with & and quote selectors and refs. Put global flags before the command. Read JSONL on stdout and errors on stderr.

Use UTF-8 JSON arrays of strings for run. Never use null for text. Choose fresh, distinct report, evidence and screenshot paths with existing parents. On timeout, inspect status and page before retrying any action that could change state. Check the running session version before using newly installed commands.

## Identify the target

If you need a snapshot after waiting, use snapshot --stable --diff in one call. The last stable sample becomes the next baseline. Apply length even with an empty changes list because trailing nodes can disappear. For performance checks compare status rpcCalls within one daemon PID. The optional Windows soak script reports throttle and resume events when sustained IDE memory growth changes its pacing. Do not poll screenshots while waiting.

When both a raw image and numbered overlay are needed, use capture RAW.png MARKED.png TARGET... with two new paths. This captures once and renders the overlay locally from that frame. Use screenshot or annotate alone if only one output is needed. Avoid screenshot polling. On Windows resources --detail shows individual IDE process counters, so check PID churn before attributing memory changes to an action.

On Windows use resources for an independent process snapshot. Match the daemon PID from status. IDE privateKiB covers all projects. If retryAfterMs is positive, wait for that cooldown before probing with page. The default CLI session can reconnect once for a standalone page, system or full snapshot on a stale connection. Refresh references after recovery. Never replay a user action or reset the IDE automatically on a timeout.

Prefer CLI for local acceptance. The optional minipilot mcp stdio server is for clients needing tool discovery or inline images. CLI device PROJECT [MODEL] and theme PROJECT dark/light call the authorized WeChat IDE endpoint directly. They do not require a MiniPilot MCP server. Use the device list first, wait for the simulator after changes and restore the original model. Never print tokens or include them in commands or reports.

Run doctor and check login. On Windows, launch starts the IDE if its HTTP service is unavailable. Use project DIR to locate the closest parent project. If a project needs opening, use -timeout 45s open PROJECT pointing at the directory containing project.config.json. Use the returned -port PORT on every automation command. Default 9420. Opening can reset page state, traces and refs. After edits prefer -timeout 45s compile PROJECT assert text '#target' 'new text' or assert data KEY JSON. Compile reopens via the IDE automation API and waits for a readable page tree. Without a distinguishing assertion it cannot confirm the new code is running. Never assume a timeout means the IDE did nothing. If several IDE profiles exist use -ide HTTP_PORT for doctor/open. Check page and snapshot against the intended app before changing state.

## Observe and act

- Use snapshot for labels and current refs, snapshot --diff after actions, snapshot SELECTOR for raw WXML. In reusable tests use a unique selector or an exact snapshot role and label like click '@button:Add'. Duplicate labels within a role fail. For ambiguous targets inspect the latest snapshot and use a verified ref. Never persist refs in test files.
- Use wait TARGET for existence, wait --gone SELECTOR for removal, wait --text TARGET TEXT for an exact text match, and wait --page PATH for navigation. After trace start, wait --network-idle requires 500 ms without tracked network activity or outstanding requests. wait --stable samples semantic nodes for 500 ms without advancing the diff baseline. Neither replaces a business assertion. Use viewport TARGET or reveal TARGET for viewport intersection. scroll TARGET Y sets a scroll-view's absolute vertical offset.
- Use layout TARGET... to inspect up to 24 unique peer targets expected fully on screen together. For a container and its children use layout --inside CONTAINER TARGET... instead. Wait for stable content first. Use assert layout to fail on hidden or zero-sized targets, bounds violations or peer overlaps beyond 1 CSS pixel. Issue indices start at 1 including the container. For long lists reveal and check each screen separately. Verify truncation, clipping and overlays with a fresh screenshot.
- Use annotate FILE.png [--inside CONTAINER] TARGET... for numbered bounds on a fresh frame. Red indicates geometry issues, arrows indicate offscreen direction. Use assert layout with -on-failure in run to retain both raw and annotated failure screenshots when supported. Standard iOS navigation offsets may be estimated. If frame geometry is unknown, inspect screenshot and layout separately. Keep original images for judging text or content covered by labels.
- Use click TARGET, fill TARGET TEXT, navigate /pages/path and back. Use tab /path for tabBar pages without query parameters, redirect /path to replace the top page and relaunch /path to reset the stack. Query pages to verify stack changes and system for viewport dimensions. Check the resulting state with assert page /path after navigation. On a timeout, inspect page, data or a new snapshot before deciding whether to retry. Never blindly repeat a submission. Keep actions within the requested test scope and avoid irreversible real transactions.
- For runtime evidence, start trace start before reproducing. After the business outcome, query errors, network --failed or console. Capture evidence before trace stop, which clears it. Keep logs and sensitive screenshots local unless sharing is requested. A trace retains 128 entries. Missing or evicted events limit conclusions.

## Gestures and simulator settings

Prefer click on a stable element. Use tap X Y for a DOM hit in viewport CSS pixels, not screenshot pixels. Check system and viewport before choosing coordinates. Use longpress TARGET, swipe TARGET left/right/up/down, or drag TARGET X1 Y1 X2 Y2 MS (100?3000 ms). Swipe and drag send touch events to the chosen element. Check actual movement or application state. For style and field debugging use style TARGET background-color, attr TARGET id or value TARGET. Avoid printing private field values.

For isolated test data use storage keys, storage get KEY, storage set KEY JSON and storage remove KEY. Only change disposable test keys. Inside run, ["mock","network","2g"] temporarily changes wx.getNetworkType. It does not throttle real requests. Use ["mock","network","restore"] after verification. If cleanup is uncertain after a timeout, reload before continuing.

For apps already using an idle local HTTP endpoint, run can serve synthetic GET responses. Use ["mock","http","http://127.0.0.1:8080/search?kind=item","200","{\"items\":[]}","500"] or replace the status, JSON and optional delay in milliseconds with "drop" to disconnect. Other requests on that port receive 404. Never stop an existing service to free a port. Assert the rendered outcome, then ["mock","http","verify"] before replacing the rule. Finish with ["mock","http","restore"]. Use synthetic data only and distinguish mock results from live backend coverage.

For pagination, detail pages or parallel requests, generate ["mock","http","routes",JSON.stringify(routes)] with 1–64 rules on one port. Each object needs url, status and body (JSON value), with optional delayMs and expect (exact hits, default at least one). The most query parameters matched wins. Use expect 1 to detect duplicate loads. After UI assertions and network idle, verify checks all rules and rejects unmatched requests. Read routeHits in declaration order.

Device controls discover the IDE port automatically or use -ide or MINIPILOT_MCP_PORT. Authorization comes from MINIPILOT_MCP_TOKEN, WECHAT_DEVTOOLS_CLI_TOKEN or an explicitly selected MINIPILOT_MCP_CONFIG JSON path. Never print or request tokens in chat. Change settings only within the requested test and verify via system and a screenshot. Report unavailable coverage.

For multi-device regression, query device PROJECT first. Use -timeout 180s matrix PROJECT CASE.json NEW_DIR "MODEL A" "MODEL B" with exact device names and a repeatable run case. This reopens the project and runs sequentially, stopping on the first failure. It rewrites screenshot paths under numbered folders. Check matrix.json, restored, each report.md and failure evidence. Allow up to 30 extra seconds for device restoration. No rollback of app data. Use ["wait","--data","loading","false"] to wait for a data value within the remaining deadline.

## Visual checks

Compare same-size PNG screenshots with diff BASE.png CURRENT.png NEW_MARKED.png [MAX_PERCENT [IGNORE_TOP_PX]]. This runs locally outside a batch. The default tolerance is zero. Review the changed pixel count, bounding box and both originals. Exclude a clock band only if appropriate to the test. Do not treat a difference alone as a regression or regenerate approved baselines without authorization.

## Verify

For repeatable tests write a UTF-8 JSON array of string arrays and run -timeout 45s -report NEW.md run CASE.json. Use .json for machine-readable reports. For a local failure bundle add -on-failure NEW_DIR before run. If a step fails, inspect failure.json and screenshot.png there. Check unavailable for missing artifacts. Treat both files as sensitive. Choose a fresh output directory, since screenshot and report paths are relative to the caller and refuse overwrite. Adapt this example to the requested app and known initial state.

```json
[
  ["assert","page","/pages/index"],
  ["assert","exists","#add"],
  ["assert","data","count","0"],
  ["trace","start"],
  ["click","#add"],
  ["assert","data","count","1"],
  ["assert","text","#count","1"],
  ["screenshot","after.png"],
  ["assert","no-errors"],
  ["trace","stop"]
]
```

Data paths use dots and zero-based array indexes. Expected data is JSON encoded inside a string. Text compares normalized WXML text including descendants. Read assertions poll for up to three seconds within the command timeout. no-errors checks only errors already observed in an active trace. Wait for the actual business result first.

A failed step halts the batch without rollback. If trace stop was skipped, collect diagnostics then stop your trace. Keep separate reports for failures and reruns. Report actual checks, skipped cases, remaining uncertainty and evidence paths. Release only sessions you started with stop. Use close PROJECT only for a disposable project window you opened or when explicitly asked. Do not close the user's IDE.
