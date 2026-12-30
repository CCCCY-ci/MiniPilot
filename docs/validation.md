# Windows simulator validation

These are observations from internal builds before the first public release, v0.0.1. The dev numbers identify test rounds. The host used Windows amd64, an i5-10200H, Go 1.27.3 and WeChat DevTools 2.02.2612010. No side-by-side benchmark against the official CLI was performed.

## Command latency

A Python harness started a separate CLI process per command, captured JSON and parsed it. Each group had one warmup and 30 serial samples including startup and exit. P95 is the 29th sorted sample. The following measurements used UTC deadlines before the final pipe-buffer adjustment.

| Command | Median | P95 |
| --- | ---: | ---: |
| -direct page | 24.9 ms | 36.1 ms |
| Session page | 24.0 ms | 32.3 ms |
| Session snapshot --diff | 55.2 ms | 164.4 ms |

Initial median `page` latency was 292.5 ms with a local Windows socket and 249.8 ms with a named pipe. Connecting took about 1 ms. Encoding a local deadline added about 250 ms. Switching to UTC produced the figures above. Session reuse primarily preserves state and avoids repeated handshakes.

## Correctness and diagnostics

- A warm session completed 100 consecutive `snapshot --diff` reads with one handshake. At the start and every 25 reads, private memory measured 48568, 49452, 50940, 51268 and 51268 KiB. Aggregate IDE memory moved from 6917 to 6925 MiB. This short test used a small page.
- Parsing synthetic WXML with 200 elements took about 0.63 ms and allocated about 95 KB. Reproduce with `go test ./internal/snapshot -bench . -benchmem`.
- Simulator checks covered reference-based input and clicks, diffs, stale-reference rejection after restart, container and bidirectional page scrolling, coordinate checks, navigation, screenshots, batches and idle exit.
- Windows named pipes without explicit buffers timed out during batch acknowledgements. A seven-step script passed with 64 KiB in each direction.
- Two buttons without IDs and one nested component button were exercised. The component changed from Nested 0 to Nested 1 and rejected a second click on the stale reference.
- Console logging, errors and asynchronous exceptions were captured. A local server returned HTTP 503, then produced loadingFailed after shutdown. The summary omitted test query parameters, headers and response bodies.
- Automated checks cover filtering, eviction counts, cleanup, component paths, duplicate replies and event reads during tracing. More work remains on multi-root layouts, IDE restarts, concurrent projects, renderers and long sessions.

## Project reload and gestures

**dev.2.** Repeating `/v2/auto` reproduced a missing initial rawPath and a disconnected client. Compile waited for the page tree and verified the updated Add v2 label. An incorrect expectation failed and the stale reference was rejected without repeating a click. Stub tests covered a single HTTP call, port changes and delayed page availability. Launch reused an existing IDE. Cold startup was not exercised.

Deliberate assertion failures were tested in direct and session modes. The session report failed at step 3 and skipped step 4. Both the screenshot and snapshot showed 1. Closing the isolated window released the port.

**dev.3.** The gesture sample passed 18 steps and 6 assertions in 2578 ms. The tap and long press fired once each. Dragging generated 10 move events across 140 CSS pixels. A separate left swipe moved about −245 pixels. The network mock reported 2g, returning to wifi after restoration and after a deliberately failed batch. A disposable storage key was written, read, removed and checked. At this point device and theme calls had only been tested against a stub MCP server.

## dev.4 — Waits and load

Use `scripts/stress.ps1` only after confirming the isolated counter project. Each round made five calls to click, assert the count, read a diff, read the page and read its data. Warmup and sampling were separate from the 1000 steps. Times include process startup and PowerShell parsing.

| Build and phase | Counter | Median ms | P95 ms | MiniPilot private KiB | IDE total MiB |
| --- | --- | ---: | ---: | --- | --- |
| dev.3, newly started IDE | 0 → 200 | 288.3 | 695.6 | 47304 → 52788 | 7019 → 9129 |
| dev.4, warmed up | 200 → 400 | 145.7 | 198.0 | 48392 → 52768 | 7392 → 7347 |
| Same dev.4 process reused | 400 → 600 | 150.6 | 194.9 | 52824 → 53336 | 7325 → 7264 |

All rounds passed. The last two used one PID and connection. Handles stayed at 173 at every 100-step sample in the third run. First-run aggregate IDE memory peaked at 9315 MiB. Load and startup state varied, so these runs cannot establish a version speedup or rule out longer-term leaks.

After fixing WXML alignment for wx:if, wx:for and virtual placeholders, conditional pages and stub regression tests passed. A delayed local request took about 1111 ms. Network idle returned about 606 ms after completion. Ignoring the first 45 rows, images at counts 200 and 400 differed by 91 pixels in a 9 × 12 box at (16, 167). Identical images produced zero differences.

## Search workflow

The simulator used a local development backend. The case opened search by role and label, entered a keyword, searched, expanded and cancelled filters, switched between two tabs and returned home.

After input, the element list and WXML briefly disagreed. The fix retries only the reads, at most twice at 50 ms intervals when time permits. A 47-step run with three screenshots took 9020 ms. Three 44-step runs without screenshots took 6655, 6259 and 6318 ms. Each passed 17 assertions. All four observed requests returned HTTP 200 without trace errors or dropped records.

The backend returned empty results. Checks covered loading completion, empty-state text and filters. Project-specific scripts and screenshots remain private.

## Local fixtures and layouts

**dev.5.** A mock GET response delayed by 900 ms exercised loading and a synthetic result card. Empty lists, dropped connections, HTTP 503, timeouts and successful retries followed. A 12.5-second delay exceeded the app's 10-second timeout. The run completed 41 steps, 10 assertions and 6 hit checks in 14745 ms. A separate no-request case failed verification at step 2 and released the port. With the real development backend restored, 44 steps and 17 assertions passed in 6543 ms with 4 HTTP 200 replies.

**dev.6.** Synthetic pagination checked cursor exhaustion, removal of the load button, navigation by a nested title, detail ID and title, and retention of page two after returning. The 29 steps and 9 assertions took 5321 ms. The first page, next page and detail routes each received one hit. A summary followed by four concurrent groups delayed by 400, 50, 180 and 100 ms took 2784 ms over 19 steps and 7 assertions. All five routes matched once. Both cases had zero unmatched requests.

**dev.7.** Layout tests used the same synthetic records. Pagination and details passed 34 steps and 14 assertions. Grouped search passed 20 steps and 8 assertions. Targets included the search field, shortcut, four navigation buttons, two result cards and detail heading. A deliberate failure required all four groups to be visible in a 753 CSS pixel viewport. The last two started near 841 and 1173. Step 14 recorded both violations in `layout.issues`. Checking the first screen and then revealing the remaining groups passed 24 steps and 9 assertions. Synthetic cases covered overlap, container overflow, zero dimensions and hidden controls. Null scrollWidth and clientWidth prevented text truncation checks.

**dev.8.** An iPhone 12/13 (Pro) simulator exposed 390 × 844 CSS pixels and 363 × 782 screenshot pixels. Estimated top offsets were 90 CSS pixels with the iOS tab bar and 91 on a regular page. Six controls were marked on the home screen. A deliberate failure at step 13 retained the original and an overlay with two downward arrows. After scrolling, 25 steps and 9 assertions passed in 5655 ms. Five routes matched once each. Synthetic PNG tests covered scales 1, 2 and 3, aspect mismatches, page changes and original preservation.

## Device automation

**dev.9.** Missing environment variables did not establish service availability. The local heartbeat returned 200. An initial 403 was resolved using the local client's entry header with authorized initialization. A stdio client read 30 models, switched between iPhone 12/13 (Pro) and iPhone 12/13 mini at 390 and 375 CSS pixels, and restored the original model. Checks covered page path, four home controls and marked screenshots. The backend was off, so images included loading and network errors. Theme switching was not tested in the IDE.

**dev.10.** Two startup requests could reach a search fixture after the page appeared stable. Waiting for both loading flags to become false before enabling five strict routes fixed the case. A two-model run passed. An incorrect container on the mini failed step 3, skipped the next round, collected evidence and restored the model.

One CLI process then alternated sizes across four rounds of search, layout, scrolling and capture. Each passed 28 steps and 9 assertions. The original Pro model was restored and verified with `system`.

| Width | Round ms | Final private KiB | Final handles |
| ---: | ---: | ---: | ---: |
| 390 | 23146 | 54116 | 149 |
| 375 | 17090 | 54652 | 159 |
| 390 | 17089 | 53948 | 159 |
| 375 | 16146 | 54092 | 159 |

The 85 one-second samples were grouped by round directory, including some switch and restore time. Peak CLI private memory was 55468 KiB. IDE memory, forced interruption and physical devices were outside this test.

## dev.11 — Session stability

A 180-second read-only run looped through `page`, `snapshot --diff` and `system`. There were 1,497 rounds, 4,491 reads, P95 of 164.43 ms per round, 37 samples, one session PID, one handshake and zero reconnects. The host had 44 matching IDE processes.

| Process | Start KiB | Peak KiB | End KiB | About 74 seconds later, KiB |
| --- | ---: | ---: | ---: | ---: |
| MiniPilot session | 46140 | 53912 | 53704 | Exited |
| IDE aggregate | 5923396 | 6230392 | 6225468 | 6035172 |

IDE memory rose by about 295 MiB and fell by about 186 MiB after reads stopped. Multiple projects, background tasks and garbage collection were not isolated. These observations cannot identify a leak. Separate 1 MiB limit tests for the session and IDE stopped only the test session.

Fault tests ran 5 times under the race detector against a mock WebSocket server. They covered a single reconnect for stale reads, stalled replies, cooldown and recovery probes, and no click replay after a lost reply. The real IDE was not deliberately stalled.

## dev.12 — Operation costs

Each operation ran 40 times with at least 250 ms between attempts. The second round reversed the order. Clicks toggled filters and restored their initial state. IDE private memory was sampled about once per second. Screenshot phases lasted 28.2 and 28.7 seconds. Other phases lasted about 10 seconds.

| Action | Median 1 ms | Median 2 ms | IDE change 1 MiB | IDE change 2 MiB |
| --- | ---: | ---: | ---: | ---: |
| page | 16.6 | 16.9 | −4.6 | −17.2 |
| snapshot --diff | 60.4 | 59.4 | −0.5 | −26.6 |
| screenshot | 705.0 | 706.3 | +160.8 | +15.6 |
| click | 24.2 | 50.7 | −32.2 | +216.4 |

The same process set remained during screenshots. One process grew by 110.9 and 60.5 MiB. Two processes appeared during the second click phase. Idle deltas were −15.5, −50.2 and +53.3 MiB. Two compilations with a home assertion took 15.54 and 13.72 seconds. PID sets differed by 25 and 23 entries, making memory attribution unreliable.

Four groups of 5 image pairs alternated separate, combined, combined and separate capture. Median latency fell from 1527.75 ms for two requests to 832.31 ms for `capture`, a 45.5% reduction on this page. Memory deltas varied. No frames were cached across requests. A long-list run using capture passed 27 steps, 9 assertions and 5 routes in 5989 ms. Both images and the Markdown report were checked.

## dev.13 — Polling and diffs

Medians include CLI startup. The absent-element case expected a timeout with a 5-second budget.

| Case | Runs per build | dev.12 RPCs | dev.13 RPCs | dev.12 ms | dev.13 ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Wait for stability and diff | 10 | 18 | 12 | 747.28 | 624.75 |
| One diff | 30 | 3 | 3 | 68.10 | 76.79 |
| Wait for missing element | 2 | 75 | 34 | 4802.24 | 4848.27 |
| Network idle | 4 | 6 | 2 | 645.94 | 532.00 |

For 2,000 unchanged nodes, the Go benchmark of `viewState.update` alone dropped from 1,860,625 B to 384 B allocated per call. End-to-end single diffs did not speed up. Node counts during filter expansion, advanced expansion, no change and collapse were 116, 139, 139 and 87. The last update only needed truncation. Asynchronous search and scrolling passed 29 steps and 9 assertions.

With the threshold temporarily lowered to 1 MiB, 228 rounds completed in 45 seconds. Throttling started after 25.83 seconds, reducing throughput from 39 to 8 rounds per 5 seconds. Synthetic samples verified resumption. The default is 64 MiB. These results do not prove the IDE will stop growing in memory.
