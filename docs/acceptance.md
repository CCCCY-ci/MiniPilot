# Acceptance testing

[Quick start](../README.md) · [Command reference](commands.md) · [Device matrix](devices.md)

## From steps to a report

Each step is an array of strings. Use a UTF-8 JSON file, optionally with a BOM. Quote even numeric arguments. JSON `null` is invalid as a step argument. An empty string is an explicit input value.

```json
[
  ["wait", "#add"],
  ["assert", "data", "count", "0"],
  ["fill", "#name", "Agent"],
  ["click", "#add"],
  ["assert", "text", "#count", "1 Agent"],
  ["screenshot", "counter.png"]
]
```

Use a copy of [the demo](../testdata/demo) with an authorized test AppID and a fresh counter. The longer [acceptance case](../testdata/acceptance.json) includes six assertions and a trace. The [smoke case](../testdata/smoke.json) collects evidence only. Run each from its initial state.

```sh
minipilot -port 9420 -timeout 45s -report result.md -on-failure failure-001 run testdata/acceptance.json
```

Use the automation port returned by `open`. Report, evidence and image paths must be new and distinct with existing parents. After preflight, the CLI creates the report exclusively. Choose `.json` or `.md`. Reports include steps, durations, image names and passed assertion counts. Inputs, expected values and raw errors are omitted. Read stderr for failure details. Later steps are skipped, and prior changes remain. If `trace stop` was skipped, inspect `errors` before stopping the trace.

| Assertion | Pass condition |
| --- | --- |
| `assert page PATH` | Paths match after ignoring the leading slash |
| `assert exists TARGET` | A matching element exists, even if occluded |
| `assert text TARGET TEXT` | Combined WXML subtree text matches exactly after whitespace normalization. Attributes are excluded |
| `assert data KEY JSON` | Value matches at a dotted path including array indices. A missing key differs from null |
| `assert no-errors` | No recorded errors. Missing traces and evicted records fail the check |
| `assert layout TARGET...` | All specified rectangles pass the [layout checks](#layout-and-screenshots) |

The first four checks retry observations for up to about 3 seconds within the shared deadline. Check the expected business result before `no-errors`. Use screenshots to verify rendering.

## Projects and navigation

```sh
minipilot project testdata/demo/pages
minipilot -timeout 45s launch
minipilot -timeout 45s compile PROJECT assert text '#add' 'Add v2'
minipilot -port 9420 page
```

- `project [DIR]` searches upward for `project.config.json` offline. `open`, `compile` and `close` require an explicit project root.
- `launch` reuses a responsive service. On Windows it can locate the IDE in the registry, launch it once and poll. Elsewhere start it manually and specify `-ide PORT`. `doctor` reports service port, login status and the executable path when available.
- `open` waits for HTTP acknowledgement. `compile` reopens automation through `/v2/auto` and waits for a page path and the first element on the returned port. Both invalidate prior session references and traces.
- `ready` means the tree is readable. Append `assert page`, `assert exists`, `assert text` or `assert data` for a change-specific expectation. The example expects a modified button. Do not use old references. Check `expectationChecked`. A timeout may mean slow startup, a blank page, compilation failure or an unmet expectation. The command does not return full compiler diagnostics.
- Stop sessions you started. Use `close PROJECT` only when authorized to close that window.

To check tab switching, navigation with parameters, redirects, back and relaunch, open a fresh copy of [the navigation demo](../testdata/navigation) and run `minipilot -port 9420 -report navigation.md run testdata/navigation.json`. The script checks paths and prints page stacks.

## Failure evidence

With `-on-failure DIR`, a failed step gets up to 4 seconds of the remaining deadline for observation. `failure.json` includes the step, action, page, snapshot, available diagnostic summaries and an `unavailable` list. Tracing must have started before the failure. Screenshots are saved separately. The caller writes the files without replaying the action. Disconnects, exhausted deadlines, preflight errors or local write failures can prevent collection. Successful runs leave no evidence directory. Keep sensitive evidence local.

## Interaction and state

```sh
minipilot viewport '#pad'
minipilot tap 80 110
minipilot longpress '#pad'
minipilot swipe '#pad' left
minipilot drag '#pad' 60 115 200 115 250
minipilot style '#pad' background-color
minipilot attr '#pad' id
minipilot value '#name'
```

`tap` uses viewport CSS coordinates for DOM hit testing. Screenshot pixels may include device chrome or scaling. Canvas hit testing is unverified. `longpress` lasts about 550 ms. `swipe` accepts left, right, up and down within the visible part of an element. `drag` takes start and end coordinates and a duration of 100–3000 ms. Touch events do not guarantee native scrolling or cross-component drops. Check the resulting state. Attribute and input values can be sensitive.

Run [the gesture case](../testdata/gestures.json) against a fresh [gesture demo](../testdata/gestures) copy with zeroed counters. Its coordinates assume a 390 CSS pixel viewport. Recheck other sizes first.

`storage keys`, `storage get KEY`, `storage set KEY JSON` and `storage remove KEY` manage individual test keys. Do not clear unrelated storage.

In a batch, `["mock","network","2g"]` overrides `wx.getNetworkType`. Supported values are `none`, `wifi`, `2g`, `3g`, `4g`, `5g` and `unknown`. Bandwidth and connectivity do not change. Avoid existing mocks. Explicitly use `["mock","network","restore"]`. Batch cleanup also attempts restoration. Reload the test project if cleanup is unconfirmed.

## Local HTTP fixtures

Use a development build already configured to query a local endpoint. Adapt the URL, selectors, response shape and expected labels to the app.

```json
[
  ["mock","http","http://127.0.0.1:8080/search?kind=item","200","{\"items\":[]}","500"],
  ["click","#search"],
  ["wait","--text","#state","No results"],
  ["mock","http","verify"],
  ["mock","http","http://127.0.0.1:8080/search","drop"],
  ["click","#search"],
  ["wait","--text","#state","Network error"],
  ["mock","http","verify"],
  ["mock","http","restore"]
]
```

Fixtures run only inside `run` on a free loopback port from 1024 to 65535. An occupied port fails immediately. GET paths must match exactly. Each specified query parameter must appear once with the expected value. Extra parameters are allowed. Unmatched requests receive 404 without forwarding. Other local processes can reach the port, so use synthetic data.

### Multiple routes and pagination

`mock http routes` registers 1–64 rules on the same port. Encode the rule array as the fourth string argument. Here the cursor selects the second page.

```json
[
  ["mock","http","routes","[{\"url\":\"http://127.0.0.1:8080/list\",\"status\":200,\"body\":{\"items\":[1],\"cursor\":\"b\"},\"expect\":1},{\"url\":\"http://127.0.0.1:8080/list?cursor=b\",\"status\":200,\"body\":{\"items\":[2],\"cursor\":\"\"},\"expect\":1}]"],
  ["click","#search"],
  ["wait","#more"],
  ["click","#more"],
  ["assert","data","items.1","2"],
  ["mock","http","verify"],
  ["mock","http","restore"]
]
```

Each rule needs `url`, `status` and `body`. Specify `delayMs` from 0 to 30000 to simulate latency. The most specific query wins. Equally specific overlapping rules fail preflight. `verify` returns `routeHits` in declaration order and fails on unmatched requests in a route set. Use `expect` for exact counts, including zero to prohibit a request. Omission requires at least one hit.

Use a 503 response with a JSON body for service errors or `drop` to disconnect. To exercise timeouts, exceed the app's own timeout and leave enough time for the batch. Verify the page and request counts separately. Replacing rules resets counts. In-flight requests keep their original rule. Restoration or batch exit closes the listener without starting a backend.

## Waits and pixel comparisons

```sh
minipilot wait --page pages/index
minipilot wait --text '#result' ready
minipilot wait --data loading false
minipilot wait --gone '#loading'
minipilot wait --stable
minipilot wait --network-idle
minipilot diff baseline.png current.png marked.png 0.04 45
```

- Condition polling backs off from 100 to 400 ms. Short-lived messages may require events or screenshots. `--gone` takes a selector, never a stale reference. `--text` compares normalized subtree text.
- `--stable` samples semantic nodes about every 120 ms until unchanged for 500 ms. It leaves the diff baseline intact and cannot prove CSS, canvas or animation stability. Use `snapshot --stable --diff` to reuse the final sample. Compare `status.rpcCalls` within the same session to measure RPCs.
- `--network-idle` needs `trace start` before the action. It waits for tracked requests to finish and 500 ms of quiet. Restart tracing after overflow of the 128-request tracker. Persistent connections can time out. Assert the application result separately.
- `diff` compares equal-sized PNGs offline, up to 8 million pixels. The optional arguments are maximum percentage changed and ignored top rows, both defaulting to zero. It emits JSON and a new PNG with marked changes. Exceeding tolerance returns a nonzero exit code.

Try the [conditional demo](../testdata/conditional) with `snapshot`, `click '#request'`, `wait --gone '#loading'`, `wait --stable` and `snapshot --diff`.

## Layout and screenshots

```sh
minipilot wait --stable
minipilot layout '#search' '#submit'
minipilot assert layout --inside '#toolbar' '#search' '#submit'
minipilot annotate toolbar.png --inside '#toolbar' '#search' '#submit'
minipilot capture original.png marked.png --inside '#toolbar' '#search' '#submit'
```

Measure up to 24 unique targets including the container. The 1 CSS pixel tolerance applies to boundaries and overlap. Targets are numbered from 1 in argument order. Use selectors, references, or role labels. `--inside` requires a fully visible container and contained children. Overlap checks exclude parent-child pairs. Check long lists one screen at a time.

`layout` reports rectangles, `ok` and issues. `assert layout` fails for `outside-viewport`, `outside-container`, `overlap` or `not-visible` (zero size or hidden by the element's own style). Geometry cannot establish text truncation, stacking, ancestor transparency or clickability.

`annotate` writes one marked image. `capture` saves both images from one screenshot request. Neither fails solely because of a layout issue. Blue boxes passed, red boxes indicate issues, and arrows point to fully offscreen targets. Geometry and pixels are sampled separately. Wait for animations to finish. A failed second write leaves the original intact.

`layout.frame.source` describes the mapping. MiniPilot prefers runtime `windowTop` or full-screen geometry. Standard iOS layouts may use `ios-navigation` or `ios-tab` estimates scaled to actual screenshot dimensions. Custom navigation and page changes can introduce error. With `-on-failure`, failed layout assertions attempt to save `screenshot.png`, `annotated.png` and measurements in `failure.json`. If mapping fails, the original may still be available.
