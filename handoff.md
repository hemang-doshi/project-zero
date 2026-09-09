# Project Zero — full project handoff

Updated: **2026-09-10 01:41 IST**. Start with [AGENTS.md](AGENTS.md) and
[snapshot.md](snapshot.md). This document records durable architecture,
boundaries, evidence and recovery context; the snapshot records the newest
checkout/process/test state.

## 1. Product direction

Project Zero is a deterministic, local-first personal environment runtime. The
daemon owns committed state; interfaces and the physical desk reflect it and must
show uncertainty honestly. Reliability, explicit authorization and explainable
state outrank additional features.

The user approved v0.3 as a dedicated native macOS command center comparable in
role—not appearance or implementation—to the Codex desktop app. The full window
is the primary project/task/intent/coding cockpit. The menu bar is limited to
focus status and H:MM:SS, desk state, pending approvals, pause/resume, open app,
settings and quit. It is not a coding UI and does not contain “Work on Project
Zero.”

The canonical spec is [PROJECT_ZERO_SPEC.md](PROJECT_ZERO_SPEC.md). The approved
plan and exact approved HTML visual are under
`docs/superpowers/{plans,specs}/2026-09-09-v03-native-command-center*`.

## 2. Durable boundaries

- Personal Mac and explicitly registered repositories only. Never discover or
  inspect the work Mac, scan the Developer directory, or infer repository scope.
- `zerod` is the sole authority for committed state, delivery, Codex supervision,
  routing, approvals and skill lineage. The app talks only to the owner-restricted
  Unix socket.
- Known intents are deterministic. Unknown conversation may use exact
  `gpt-5.6-luna` medium only after adversarial repository/sentinel isolation is
  proven. Luna has an empty private cwd, no tools, network, project context,
  capability roots or approvals. Any boundary item disables it until restart.
- Exact `gpt-5.6-sol` medium handles explicitly authorized registered-repository
  work. Typed explicit coding may start directly; inferred/problem-description
  coding is a proposal; voice coding always stops in an editable composer.
- Codex must be App Server 0.153.4 with ChatGPT auth. Never request/store an API
  key, route to pay-as-you-go billing, read private Codex databases/files/sockets,
  silently substitute a model or retry an uncertain turn.
- Local transcription uses exact FluidAudio 0.15.6. No cloud audio, Codex realtime
  audio, Handy, PCM/temp-file retention or spoken TTS is part of v0.3.
- Skill evolution is explicit and bounded. Evidence is Zero-owned tasks plus
  explicit corrections only. No automatic model calls, continuous monitoring,
  Hermes Agent runtime/provider/session/memory/messaging code, DSPy or OpenAI SDK.
- Preserve production history, grants, paired keys, runtime Keychain authority,
  signing identity and rollback data. Use isolated development data and never
  start a second daemon against production.
- The user waived the old soak/evaluation time gates. Do not restart the paused
  hourly AI automation or obsolete local soak collector.
- Leave the physical display-band investigation untouched unless the user reopens
  it. Do not report host tests as hardware acceptance.

## 3. v0.3 architecture and code map

| Area | Location and contract |
| --- | --- |
| Daemon/CLI | `core/cmd/zerod`, `cli/cmd/zero`; Go runtime with serialized durable mutations and diagnostics. |
| Storage | `core/storage`, `core/runtime`; SQLite WAL/FULL, migration level 2, durable events/projections/operations/approvals/skill lineage. |
| Native API | `core/api/{unix,ui,codex_*}.go`, `core/updates`; owner Unix HTTP/JSON, snapshot plus 25-second change poll, 1,024-entry monotonic ring and stale-cursor resync. |
| Delivery | `core/api/{nodes,control_window}.go`, runtime delivery code; one reliable control invocation in flight per node, result/deadline release, control before replaceable audio and correlated traces. |
| Native app | `apps/macos/Sources/ZeroApp`, `ZeroKit`, `ZeroVoice`; normal SwiftUI window plus compact menu, typed actor client, narrative task view, approvals, composer and local PTT. |
| Codex | `integrations/codex`; bounded supervised JSON-RPC 2.0 App Server 0.153.4, ChatGPT-only auth, exact model check, pagination, activity normalization and crash backoff. |
| Routing | `core/routing`, `core/runtime/codex*`, `core/api/codex_commands.go`; deterministic first, explicit Sol ownership, proposal gates, durable acquire-once operations and terminal uncertainty. |
| Skills | `core/skills`, `core/runtime/skills.go`; bounded Hermes Phase-1 semantics, thresholds, seeded train/validation/holdout, 12-turn budget, benchmark gate, SHA-256 artifacts, activation/promotion/rollback lineage. |
| Firmware | `nodes/esp32-desk/main`; authenticated WebSocket, separate audio/control queues, main-loop overflow teardown/reconnect and render timing results. |
| Release | `core/release/manifest.json`, `tools/{build-macos,install-release,release-gen,schema-gen}.py`; product/build 0.3.0/0.3.0-1 with protocol/render/database compatibility preserved. |

The native task view groups by the exact canonical registered repository path;
unmatched tasks remain in Inbox. The live snapshot does not synchronously list
Codex history: task enumeration has its own 15-second bounded request, queries
each registered project before the bounded Inbox list, and refreshes on thread,
turn and resync changes. App Server `notLoaded` is a dormant task state and is
presented as **Idle**. Externally active tasks are read-only. An idle matching
task may be explicitly claimed/resumed by this daemon. Codex remains the
transcript/tool-history source of truth; Zero persists bindings, approval state,
evidence references, candidate metadata and lineage only.

Approvals are durable while their live JSON-RPC request exists. A restart expires
unresolved approval and skill work rather than replaying it. No uncertain turn is
automatically retried.

Skill suggestions require at least five relevant evidence records across three
tasks with two explicit corrections. Generation/evaluation uses the existing
Codex bridge, one run at a time, maximum 12 turns, cancellation and no retry.
Activation requires all constraints, zero critical regressions and at least ten
percentage points held-out improvement. Versions are immutable digest-addressed
artifacts; project activation, global promotion and rollback are separate explicit
operations.

## 4. P0 native memory incident

The user supplied a macOS application-memory alert showing Zero at 72.75 GB. The
isolated development app and daemon were stopped immediately; production was
left running. A controlled reproduction proved a real Zero leak: RSS exceeded
1,069,264 KiB in roughly 12 seconds and `vmmap` found ~919.5 MiB resident
`MALLOC_SMALL` allocations across roughly nine million allocations.

Sampling identified SwiftUI `MenuBarExtraController.updateButton` continuously
regenerating the status item. The cause was a one-second `TimelineView` embedded
directly in the `MenuBarExtra` label, not a local LLM or FluidAudio model. No
Project Zero voice-model directory existed and the ASR model was never loaded.

The label and opened compact menu are now event-driven; the main-window elapsed
timer uses a stable reference-date schedule. Two subsequent crashes were also
diagnosed rather than attributed to memory: a Swift 6 actor-isolation trap in the
Core Audio tap and SwiftUI menu-host recursion. The tap now owns realtime state
outside MainActor and the menu contains no live `TimelineView`.
`tools/test-macos-memory.py` is a pre-install guard. The current signed bundle ran
120 seconds with a 140.8 MiB peak under a 256 MiB ceiling, and an installed full
quit/relaunch settled at 121.8 MiB without a new crash. Full measurements are in
[the incident evidence](docs/evidence/2026-09-09-v03-native-memory.md).

## 5. Installation and recovery state

Installed production is signed v0.3.0 build 0.3.0-1 at
`~/Applications/Zero.app`; data and socket are
`~/Library/Application Support/ProjectZero/{zero.db,zero.sock}`. The
LaunchAgents are `dev.projectzero.zerod` and `dev.projectzero.menu`. The v0.3 app
preserves bundle identifier/LaunchAgent continuity while renaming the executable
to `ZeroApp` and setting `LSUIElement=false`.

The persistent signing identity is **Project Zero Local Release**. Runtime
authority lives under Keychain service `project-zero.runtime-authority`. Never
print/export/regenerate it to suppress prompts or copy it into SQLite/logs.
Installation preflights authority, stages a signed bundle, captures a consistent
SQLite/WAL backup and restores on failed health. The preceding production upgrade
passed health and preserved history, grants, paired keys and Keychain identity.
Its current rollback snapshot is
`~/Library/Application Support/ProjectZero/recovery/1788980384385453000`.
The newest signed functional patch is built but not installed. Its real upgrade
attempts stopped before staging or production mutation because macOS requires
the owner to enter the login-keychain password and choose **Always Allow** for
the newly signed `zerod` binary. Do not bypass or replace that identity.
Installer tests and dry-run cover old `ZeroMenu` termination and v0.2 rollback
compatibility; a full installed rollback rehearsal remains unaccepted.

Development and production intentionally share `dev.projectzero.menu`. Process
cleanup and diagnostics must select the exact executable path, not only the
bundle identifier. The final process check contains exactly one production
`zerod` and one installed `ZeroApp`; the app is open at the functional approval
gate.

Read [v0.3 installation](docs/runbooks/v03-installation.md),
[v0.3 development](docs/runbooks/v03-development.md),
[v0.3 privacy](docs/runbooks/v03-privacy.md), and
[hardware recovery](docs/runbooks/hardware-recovery.md) before deployment.

## 6. Hardware state and unresolved acceptance

Desk hardware is a classic ESP32-D0WD-V3 rev 3.1 with 4 MB flash and a 128x160
ST7735-compatible portrait display. BOOT is GPIO0; reset/EN is never an input.
Current USB path is `/dev/cu.usbserial-1420`; always re-enumerate rather than guessing.
Times Gate at `/Users/hemangdoshi/Developer/times-gate` is read-only reference.

The old build-7 physical capture hit `ZERO COMMAND QUEUE OVERFLOW` after 340 audio
frames / 313 accepted and did not recover. The current v0.3 firmware uses one
in-flight control, an eight-pointer actual-size queue, control-before-audio
draining, reliable result retry/ack, explicit teardown for Wi-Fi/overflow,
ESP-IDF socket auto-reconnect for ordinary transport loss, serialized Wi-Fi
association, no Wi-Fi power save and discovered IPv4 transport with `zero.local`
certificate validation. Changed Git state and live App Server lifecycle state
replace the desk render; unchanged observations do not churn it. Focus state and
elapsed time are centered by actual glyph width. Only the app partition at
`0x10000` was flashed; NVS and provisioning were preserved. The hash-verified
flashed image was
`50a7fb03f5a47d1fe15e5ab0dcc841b3cb5a8bc7867eaee672510972c7d7a373` and first
authenticated online at 8.032 seconds with zero observed queue overflows.

The earlier transport build once completed a 50-command run, but a later exact
run exposed repeated TLS timeout/reassociation churn. That earlier metric is not
acceptance for the current patch. The installed daemon still lacks the current
15-second TLS-handshake headroom and live Codex-desk update, so the exact combined
reconnect and 50-command physical gate must run after the Keychain-approved
upgrade. Never report that remaining gate as passed from host tests or the prior
binary.

The display’s dark horizontal band persisted on stationary gray with drawing
paused and did not disappear after reference initialization. That implicates
panel/cover/controller response, but the exact cause is unproven. The user said to
leave it. Do not run `PANELTEST` or `PANELGRAY` unasked.

Private recovery images under `.runtime/recovery` contain keys/provisioning. Never
commit, print or upload them. Routine firmware upgrade writes only application
offset `0x10000`; do not erase all flash. Opening serial resets this board even
with DTR/RTS disabled, so account for the interruption in future evidence.

## 7. Verification status and next safe step

Functional repair checkpoint `0c3e79e` passes Go race/Python, 26 Swift tests (one normal
environment skip), firmware host/ESP-IDF build, generated release/schema checks,
renderer and installer tests, signed bundle verification and upgrade dry-run.
The current physical image booted and authenticated cleanly, but the exact
installed-daemon/firmware reconnect and 50-command run remains pending.

Next safe step: have the owner complete the Keychain password prompt with
**Always Allow**, rerun the signed upgrade, verify the snapshot is fast and small,
all registered-project tasks plus Inbox load separately, a selected dormant task
loads its activities while labeled Idle, and voice assets remain installed. Then
run the physical reconnect/50-command gate, update evidence, commit, and stop for
the user's functional approval. Do not begin visual redesign. Luna isolation,
bundled PCM accuracy, permission-denial/hotkey-conflict matrix and a full installed
rollback rehearsal remain acceptance work. Luna stays fail-closed until isolation
is proven.

For a takeover: inspect git status, source/installed versions and processes; use
only the `codex/v03-native-app` worktree; preserve the primary checkout’s unrelated
files; run development with an explicit temporary `--data` path; and update this
handoff plus snapshot before ending.

The current functional repair checkpoint is `0c3e79e`; this documentation
reconciliation records its still-pending Keychain, installation and physical
gates.
