# Current working snapshot

Updated: **2026-09-09 18:25 IST**. Read [handoff.md](handoff.md) for project context and recovery details. Every agent must refresh both files after substantive work.

## User’s latest direction

The user approved and authorized implementation of the complete Project Zero v0.3 native command-center plan. The native macOS application is the primary cockpit; the menu is a compact status/approval/quick-control companion. Restore acknowledged sub-second display delivery, add the bounded Codex App Server bridge and exact Luna/Sol routes, local FluidAudio push-to-talk, and the explicitly approved skill-evolution loop. Leave the display-band investigation untouched and do not install production before all relevant gates pass.

Known commands remain deterministic. Luna is `gpt-5.6-luna` medium and must stay unavailable until the pinned App Server passes the fail-closed isolation gate. Sol is `gpt-5.6-sol` medium for explicitly authorized repository work. Reuse ChatGPT-backed Codex auth only; no API key, automatic fallback, or automatic model calls.

## Checkout and installed state

- Primary checkout: `/Users/hemangdoshi/Developer/project-zero`, branch `build/v0.2`. The unresolved build-7 investigation was preserved as commit `486c465`; unrelated untracked `.vscode/` and `docs/evidence/2026-09-08-soak-hour-1.md` remain only in that checkout.
- Active implementation checkout: `/Users/hemangdoshi/Developer/project-zero/.worktrees/codex-v03-native-app`, branch `codex/v03-native-app`, based on `486c465`. Its ignored `.runtime` links to the existing local toolchain only; development data remains isolated.
- Source manifest and installed runtime/CLI/app/desk: **0.2.0, build 0.2.0-7**. Wire protocol `0.1`, render schemas `0.1`/`0.2`, migration level `2`. Desk advertises `artwork=rgb565-32`, `audio=levels-v2`.
- Production app: `~/Applications/Zero.app`; data/socket: `~/Library/Application Support/ProjectZero/{zero.db,zero.sock}`. `zero` resolves through `/opt/homebrew/bin/zero` to the bundled CLI.
- Services: `dev.projectzero.zerod` and `dev.projectzero.menu`. Latest read-only check found one runtime and one menu process. No upgrade preflight remained pending; build 7 installed successfully.
- `zero doctor` at 12:33 IST: runtime RUNNING, audit chain VALID, desk OFFLINE with last seen `2026-09-09T06:29:42.141Z`, old simulator OFFLINE. This is a point-in-time result; the desk has moved between online and offline during the unresolved incident.
- Focus session `1788913498387-dfc67f5f489247d2685e37b0`: project `project-zero`, state RUNNING, revision 13. Elapsed was 23,710,248 ms when read; it continues advancing. No session command was issued in this review.
- Codex CLI remains `0.153.4` and reports `Logged in using ChatGPT`. Its supported `app-server --stdio` initialized successfully and a live `model/list` returned GPT-6 Astra, GPT-5.6 Sol, Terra and Luna, and GPT-5.5 with their supported reasoning efforts. The bounded probe exited; no Codex coding turn or model response was started.

## Active v0.3 implementation inventory

- Checkpoint 1 is committed at `e5b969c`: the canonical spec is v0.3, the approved HTML/metadata match their source byte-for-byte, and the approved plan is saved.
- Checkpoints 2–3 are implemented but not yet committed: one reliable node control invocation can be outstanding; matching result/deadline releases it; control drains before replaceable audio. Firmware frame/queue overflow requests a main-loop teardown that stops/destroys the actual WebSocket, clears queues/session state, sets `ws = NULL`, and reconnects. Results carry revision and render timing.
- Durable `delivery_trace` entities correlate command commit, transport send/retry, device render completion and result receipt, with queued/connected/retrying/failed/acknowledged states and safe adoption of pre-v0.3 queued work.
- `core/updates` provides a 1,024-change monotonic ring with blocking wakeup, timeout and stale-cursor resync. `/v0.1/ui/snapshot` and `/v0.1/ui/changes` are registered on the owner socket. Typed Swift DTOs and `ZeroAPIClient` support 25-second polling and a 2 MiB response bound; the app has not yet switched from its old refresh loop.

## Latest results and open failures

- Worktree baseline on 9 September: `make test`, Swift package tests, ESP-IDF/host firmware tests, actual-renderer pixel tests, release/schema checks, and installer tests passed. New focused Go runtime/API/update/integration tests, Swift DTO tests, C lifecycle host test, renderer tests, and a full ESP-IDF build pass. One Swift live-socket test remains intentionally skipped because no development daemon was started.
- **Connection issue NOT fixed.** Last build-7 physical capture, `.runtime/flow-acceptance.log`, reached 340 audio frames / 313 accepted, then `ZERO COMMAND QUEUE OVERFLOW`; firmware set socket/welcomed false and remained offline for the rest of that capture. At 12:33 IST, `zero doctor` reported the desk OFFLINE with last seen `2026-09-09T06:29:42.141Z`; the daemon log contains repeated `capability.invoke` write timeouts and closed-connection failures. The command commits locally and the connected-node loop polls pending display work every 100 ms, so the user-observed roughly 20-second pause/resume delay is evidence of broken link/retry/reconnect behavior, not the intended dispatch cadence. Do not claim the receipt window established stability.
- **Display band unresolved, user says leave it.** The supplied photo shows a dark horizontal band through the header and into the background. White was clean; stationary gray retained the band with drawing paused. Full reference initialization did not remove it. Panel/cover/controller behavior is implicated; exact physical cause is not established.
- The earlier desktop-attachment blocker has materially changed: this installed Codex now exposes a supported app-server transport that can reuse the existing ChatGPT login and list/start model-backed work for a custom frontend. End-to-end Project Zero thread handling, approvals, cancellation, tool isolation and voice transcription are not implemented or proven. Optional model parsing remains disabled in the current runtime.
- Keychain access eventually succeeded across upgrades, but prompts recurred. Unattended permission retention across replacements is **not proven**.
- User confirmed BOOT operation earlier, moving waveform on an earlier build, and the manual “Zero setup check” notification. This does not prove latest-build stability or an actual 45-minute reminder firing.

## Processes, evidence and next action

The last bounded serial capture is no longer an active tool session; no new collector was started for this handoff. The read-only Codex app-server/model-list probe exited normally. Production services were left running and user state unchanged. `git diff --check -- snapshot.md handoff.md` passed after documenting this review. Do not restart the paused hourly AI automation or obsolete soak collector.

Commit the tested transport/change-channel slice, then replace the menu-only Swift scene with the approved `ZeroApp` shell and snapshot/change reducer. Do not flash or alter production while developing. Physical latency/reconnect acceptance remains pending and must not be inferred from host tests.
