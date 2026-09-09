# Project Zero — full project handoff

Updated: **2026-09-09 19:50 IST**. Start with [AGENTS.md](AGENTS.md) and [snapshot.md](snapshot.md). This document supplies durable context; the snapshot supplies the newest checkout/installation/test state. Every agent must maintain both.

## 1. Current user direction and project purpose

The user reaffirmed that Project Zero needs a dedicated native macOS application comparable in role to the Codex desktop app. That application is the primary cockpit and abstraction layer. The menu bar is a compact companion for status, permissions/approvals and useful quick controls; it must not be the main project-selection, intent-entry or coding interface. Remove the menu's “Work on Project Zero” workflow from the product direction. Show elapsed focus time with hours in the native app instead of unbounded minutes. The reported roughly 20-second menu pause/resume-to-ESP32 delay is a major reliability defect; connected propagation should feel immediate and offline/queued state must be explicit.

The user approved the v0.3 design and explicitly authorized its implementation. Reuse ChatGPT-backed Codex App Server auth only: general typed/transcribed unknown input may use GPT-5.6 Luna medium after isolation proof, while explicit coding uses GPT-5.6 Sol medium. Preserve deterministic parsing, do not fall back to another model or an API key, and make no automatic model calls. Continue to leave the display band alone.

Project Zero is a personal, local-first environment runtime on the personal Mac, with a dedicated ESP32 desk display. The everyday loop is: explicitly select a project, start focus, see elapsed/state/connectivity plus Git, observed agent status and Spotify, pause/resume using BOOT, and recover durable state across restarts. The runtime owns state; interfaces reflect committed state and show uncertainty honestly.

The user values execution after planning, predictable installation, consistent versions and minimal configuration burden. Avoid repeated approval questions for already-authorized reversible work. Use one agent in the same task, meaningful test-first changes and evidence before completion claims. Do not hide an unsupported integration or a physical failure behind a passing simulator test.

Canonical product specification: [PROJECT_ZERO_SPEC.md](PROJECT_ZERO_SPEC.md), now deliberately ratified as **Version 0.3**. The approved v0.3 plan and exact finalized visual artifact are under `docs/superpowers/{plans,specs}/2026-09-09-v03-native-command-center*`. The v0.2 documents remain historical release context.

- [v0.2 complete implementation and reliable installation](docs/superpowers/plans/2026-09-09-v02-release.md)
- [release design](docs/superpowers/specs/2026-09-09-v02-release-design.md)
- Earlier plans in `docs/superpowers/plans/` explain v0.1 and the initial v0.2 preview.

**Read older documentation as historical.** In particular, README still contains legacy `.runtime/live` launch/flash examples and outdated “soak in progress / preview not installed” statements. Production is now installed; use the runbooks and snapshot instead of those old startup examples.

## 2. Decisions and boundaries that persist

- Personal Mac only. Never discover, enroll, inspect or collect context from the work Mac. Do not scan the Developer directory. Additional personal repositories require explicit registration; only Project Zero is initially registered.
- Codex integration is now authorized only through the supervised pinned App Server. Persist Zero-owned bindings/approvals/evidence metadata, but leave transcripts/tool history in Codex and never scrape private Codex storage. Externally active threads are read-only; turn completion is not objective completion.
- Spotify observation uses the installed Mac application; no playback controls, account API or automatic app launch. **Later user amendments authorized artwork and a real bass-reactive waveform**, superseding the original no-artwork scope. No microphone, raw audio storage/transmission, or artwork rotation.
- BOOT pauses/resumes focus regardless of media. Reset/EN is never an input button. Offline presses are discarded.
- Three bounded routines: Git refresh during focus, verified relevant Codex completion once (blocked with observation), and a reminder at 45 accumulated active minutes. Reminders do not pause focus. Unreviewed firings do not count as correct.
- Known intent phrases resolve locally. The approved v0.3 route contract replaces the older optional-parser limits: Luna is tool-free/read-only/empty-cwd and fail-closed behind adversarial isolation; Sol is exact-project workspace-write with network disabled and user-routed approvals. Neither route automatically retries uncertain turns or substitutes models.
- User explicitly **waived the 24-hour soak and 14-day evaluation release gates**. No scheduled AI checks or automatic model calls. The hourly `project-zero-hardware-soak` automation was recorded PAUSED; the obsolete local collector was stopped. Preserve incomplete evidence; do not restart either.
- Keep “implemented,” “ready for evaluation,” and “accepted” distinct. Full v0.2 is not accepted; Codex outcomes, hardware reliability and other checks remain open.

## 3. Architecture and code map

| Area | Location and contract |
| --- | --- |
| Daemon / CLI | `core/cmd/zerod`, `cli/cmd/zero`. Go modular runtime, separate UI lifecycle. |
| Durable storage | `core/storage`, `core/runtime`. modernc SQLite, WAL/FULL, foreign keys and versioned migrations. Transactions cover durable events/projections/decisions/invocations/outbox; serialized mutation path. Preserve existing history/grants/identity. |
| Local interface | `core/api/unix.go`, `ui.go`, `peer_darwin.go`, and `core/updates`. Owner-restricted Unix HTTP/JSON plus v0.3 snapshot and 25-second change long polling. The change ring is live/in-memory, monotonic, bounded to 1,024 entries, and forces snapshot resync after cursor staleness. |
| Node transport | `core/api/nodes.go`, `control_window.go`, `core/protocol`, `sdk/go`. Mutually authenticated TLS WebSockets with one reliable control invocation in flight per node, matching-result/deadline release, control-before-audio ordering, bounded JSON, session fencing and reconciliation. |
| Policy and effects | `core/runtime/actions.go`, `dispatch.go`. Permission states DENIED, ASK, SESSION_ALLOWED, ALWAYS_ALLOWED; deny precedence, exact-action approval, deadlines, desired display restoration and transactional outbox. Never blindly repeat an uncertain non-idempotent effect. |
| Projects / focus / context | `core/runtime` personal/session/context code. Stable project registration and aliases, explicit end/switch, accumulated elapsed time, provenance/freshness and explicit override precedence. RUNNING time includes runtime downtime; PAUSED time freezes. Projection rebuild must not dispatch physical effects. |
| Integrations | `integrations/git`, runtime integration/workers code, native helpers. Fixed Git arguments/timeouts on registered paths only, no fetch/scripts/file mutation. Integration work stays outside serialized transactions. Spotify nominally polls every 2 s while enabled/running; Git every 15 s during focus. |
| Native UI | `apps/macos`: `ZeroApp` is a normal three-pane SwiftUI window plus compact `MenuBarExtra`, preserving bundle and LaunchAgent identities. `ZeroKit` owns typed DTO/transport; helpers remain separately scoped. The approved project-first design, change long-poll, persistent command identity, desk uncertainty and H:MM:SS timer are implemented in the current checkpoint. |
| Codex bridge | `integrations/codex`, `core/api/codex_routes.go`: supervised pinned `0.153.4` App Server over bounded newline-delimited JSON-RPC, ChatGPT-only auth, exact model validation, paginated metadata/turn/item reads, exact-path project grouping and external-active read-only policy. The generated v2 contract and digest are checked in. Mutating turns, approvals and routing remain the next checkpoint. |
| Routing / operations | `core/routing`, `core/runtime/codex.go`, `core/api/codex_commands.go`: deterministic commands bypass models; inferred/voice coding is an editable proposal; explicit typed Codex imperatives select exact Sol medium. Durable acquire-once operations bind owned threads and make uncertainty terminal. Luna is hard-disabled pending its isolation gate. |
| Local voice | `apps/macos/Sources/ZeroVoice`: exact FluidAudio `0.15.6`, explicit local model acquisition, microphone capture converted to 16 kHz PCM in memory, transcript-only finish, Carbon `⌥Space`, HUD and exact reversible auto-send policy. No cloud audio path or temporary PCM file exists. |
| Skill evolution | `core/skills`: bounded Phase-1 semantics only, adapted with provenance from the approved Hermes self-evolution commit. Eligibility, seeded splits, constraints, held-out gate, 12-turn budget, immutable SHA-256 artifacts, project scope and rollback are implemented; durable candidate API/run orchestration remains pending. |
| ESP32 | `nodes/esp32-desk/main`: protocol parser, rendering, provisioning, keys, debounced BOOT, Wi-Fi/WebSocket lifecycle. |
| Schemas / generators | `proto/schemas`, `proto/fixtures`; `tools/schema-gen.py`, `tools/release-gen.py`. Display fixtures run in Go and C. Do not manually diverge generated metadata. |
| Install / recovery | `tools/build-macos.py`, `install-release.py`, `setup-signing.py`; `docs/runbooks/`. |

CLI scope includes status/doctor/version, nodes/pairing/revocation, grants/capabilities/approvals, events/state/audit, projects, session start/pause/resume/end/show, context show/assert/clear/explain, local intent parse/run/explain and `run`, integration controls, typed automation policies/history and costs. The preview contains substantial implementations; **do not assume every planned command/schema/error/physical gate has been exhaustively audited**. Follow the latest checklist and tests.

## 4. Installation, release identity and production state

Current installed build remains 0.2.0-7; active source changes are isolated on `codex/v03-native-app`. `core/release/manifest.json` remains the source of version truth. v0.3 will be product/build 0.3.0/0.3.0-1 while protocol 0.1, render 0.2, and database level 2 stay unchanged.

Production locations:

- `~/Applications/Zero.app`, bundled `zero`, `zerod`, `Zero Observer.app` and `Zero Audio.app`.
- `~/Library/Application Support/ProjectZero/zero.db`, `zero.sock`, `daemon.log`, installation receipt and `recovery/`.
- `/opt/homebrew/bin/zero` symlink to the installed CLI.
- LaunchAgents `dev.projectzero.zerod` (one production runtime) and `dev.projectzero.menu` (login UI). Closing the interface must not stop the daemon.
- `.runtime/live` is the preserved legacy source/recovery reference, **not** a second current production data directory. Development data must remain isolated and visibly selected.

Persistent local signing identity: **Project Zero Local Release** in login Keychain. Bundle identities include `dev.projectzero.menu`, `dev.projectzero.observer`, `dev.projectzero.audio`; runtime designated identity is `zerod`. Runtime authority is stored under Keychain service `project-zero.runtime-authority`. Never print/export it, regenerate it to work around a prompt, or copy it into SQLite/logs.

Installation preflights Keychain access before stopping the old service, stages the signed app, takes a consistent SQLite backup including WAL, saves app/config/database, switches the service, health checks and attempts restoration on failure. An early failed cutover exposed Keychain and launchd timing problems; foreground preflight and bootstrap retry were added. Later upgrades completed. **Keychain prompts still recurred across builds despite the same designated signing requirement; automatic permission retention is not proven.** The user approved prompts locally. Never request passwords or automate the security dialog.

Full installed rollback is not physically exercised. Automated failed-health restoration and consistent WAL backup tests pass. The oldest legacy backup predates a complete Zero.app and needs the legacy manual procedure; newer snapshots include app/database/config. A deliberate database rollback loses post-snapshot history from the restored view, so preserve a current backup first.

See [installation runbook](docs/runbooks/v02-installation.md) and [hardware recovery](docs/runbooks/hardware-recovery.md) before any upgrade/flash.

## 5. Hardware and media implementation

Verified hardware: classic ESP32-D0WD-V3 rev 3.1, 4 MB flash; ST7735-compatible 128×160 portrait display; SPI SCLK 18, MOSI 23, CS 5, DC 16, reset 17; BLACKTAB orientation, 8 MHz SPI; fixed backlight is an acknowledged hardware exception. BOOT GPIO0. USB was `/dev/cu.usbserial-1410`—re-enumerate if absent, do not guess another board.

Times Gate reference: `/Users/hemangdoshi/Developer/times-gate`. Reuse verified hardware/render/audio lessons, not TG2 transport/security. Keep it unchanged.

Current screen: one project header, focus state and timer, Spotify text on the left, 32×32 artwork centered at x48..79/y85..116, narrow waveform on the right, Git/Codex and connectivity footer. Text is bounded/truncated; no automatic screen rotation. Media layout is physically visible, but the user reported the persistent band described below.

Artwork: native helper reads Spotify artwork URL, permits bounded HTTPS images from the expected Spotify CDN, refuses redirects, limits download/time/image dimensions, converts to exactly 2,048 RGB565 bytes and caches one small image. Runtime stores deduplicated assets; sends artwork only to advertising nodes (`rgb565-32`). Older displays retain text/focus compatibility.

Audio: `ZeroAudio` adapts Times Gate’s Spotify-only process tap; `BassFilter` measures roughly 40–200 Hz energy. PCM stays in RAM; helper emits normalized level/bass bytes. Runtime keeps latest levels in RAM and checks Spotify enabled/freshness, paired profile and display permission. Firmware interpolates/damps the narrow trace and flattens stale/paused/disconnected input. Mac audio capture needs OS permission; text/focus must continue without it.

### Unresolved connectivity incident — important

Do not repeat the earlier completion claims. Initial streaming sent about 20 JSON samples/s on the control WebSocket. A single command/audio receive queue overflowed; separating/coalescing audio helped the waveform, but recurring outages remained. Subsequent evidence:

1. Send-lock timeout while receiving continuously → enabled Espressif’s separate TX lock. This removed an observed lock-contention failure, **not all outages**.
2. Audio age grew into seconds, TLS read failures and server write deadlines followed → increased connection I/O timeouts from 3 to 10 seconds, preserving 500 ms audio freshness. **Still failed**. Wi-Fi association/DNS lookup failures also appeared during reconnect; do not attribute every failure to the same cause.
3. Latest build 7 introduces `levels-v2`: at most one audio update in flight, receipt-bound sequence/session, max 10 Hz; newest sample replaces superseded samples only after receipt. Tests prove matching/duplicate receipt behavior. However, the final real-device capture still hit **command queue overflow**, after 340 received / 313 accepted audio frames, and reported socket/welcomed false thereafter.

Current command queue has two 8,193-byte slots; audio has a separate 1,024-byte overwrite slot. The overflow path sets the firmware `connected` flag false without necessarily closing/restarting the underlying WebSocket. This is an important observed failure path, not a verified complete root cause. A future authorized investigation should model control-message bursts/ACKs and lifecycle recovery; do not simply keep increasing queues/timeouts and declare victory.

The v0.3 branch now prevents daemon invocation bursts and makes frame/command overflow a sticky reconnect request. The firmware main loop clears the authenticated session queues, stops and destroys the actual client, nulls `ws`, and starts a fresh connection. Capability results include render completion/duration, and durable delivery traces cover commit/send/retry/render/result. Host, Go and ESP-IDF tests pass. **This is not physical acceptance**: the 50-command p95/max and Wi-Fi reconnect gates still require an isolated signed build and real device run before production.

`core/api/telemetry.go`/test and the latest changes are uncommitted. Receipt message type is in the envelope list, but a separate receipt-body schema/conformance audit is still missing. Receipt handling currently also passes through general `Seen` metadata persistence; review that cost and lifecycle behavior if resuming flow-control work. Missing receipts suspend streaming until receipt/session recovery; that behavior needs physical coverage.

Evidence: `.runtime/flow-acceptance.log` is the latest failed capture; earlier `.runtime/link-build6-acceptance.log`, `link-final-acceptance.log`, `link-tx-lock-acceptance.log` explain rejected fixes. [Display/link evidence](docs/evidence/2026-09-09-display-link-debugging.md) may end before the latest interrupted capture; this handoff/snapshot explicitly supersede optimistic or in-progress lines there.

### Display band — leave alone unless user reopens it

User photo: `/Users/hemangdoshi/Downloads/IMG_7296.heic` (local personal reference, not committed). A dark horizontal band crosses the project header and extends into the background. The renderer’s pixel output has no blank header row. White appeared clean, but a stationary solid-gray screen retained the band with drawing paused. Restoring full Times Gate/Adafruit BLACKTAB frame-rate/power/VCOM/gamma initialization did not remove it.

This implicates panel/cover/controller-level response rather than the text/waveform painting. **Exact physical cause is not established; do not claim confirmed dead pixels or a repaired panel.** The user said to leave it. USB diagnostic commands `PANELTEST` (white, 15 s) and `PANELGRAY` (gray, 30 s) return automatically; do not run them unasked now.

## 6. Codex interface and acceptance status

[The earlier bounded Codex investigation](docs/evidence/2026-09-09-v02-codex-boundary.md) correctly found no supported way for Zero to attach to and observe a desktop-owned Codex turn at that time. The installation/interface has now materially changed. The pinned standalone CLI remains `~/Library/Application Support/ProjectZero/toolchains/codex-0.153.4/codex`, `/opt/homebrew/bin/codex` points there, and `codex login status` reports `Logged in using ChatGPT`. This binary exposes `codex app-server` over stdio, Unix socket or WebSocket. A bounded stdio probe initialized successfully and `model/list` returned the models available to this account. This supports building a Project Zero-owned Codex frontend without reading credentials or depending on a private desktop database/socket; it does not retroactively make desktop-observation claims true.

Live advertised routes on 2026-09-09 were confirmed again through the implemented bridge against an isolated development daemon:

- `gpt-5.6-luna`: low, medium, high, xhigh and max; default medium; text/image input.
- `gpt-5.6-sol`: low, medium, high, xhigh, max and ultra; default low; text/image input.
- `gpt-5.6-terra`: balanced coding route; low through ultra; default medium.
- `gpt-6-astra`: low through ultra; no model named GPT-6 Luna was advertised.

The intended first routing policy is deterministic local parsing for known Zero commands; GPT-5.6 Luna medium for general text, locally transcribed voice and ambiguous intent interpretation; and GPT-5.6 Sol medium for explicit coding work. The app-server's advertised models do not accept audio directly, so voice requires a separate transcription layer. Using an OpenAI Realtime/audio API would be a separate API-auth/billing path; a local transcription path keeps the Codex ChatGPT login as the only model authentication. The read-only bridge now rejects non-ChatGPT accounts and missing exact models, with no fallback, and successfully lists tasks without reading Codex storage directly. Before enabling model parsing, prove bounded context, structured output, approval behavior, cancellation and that the non-coding route cannot acquire repository/shell tools. The current Zero runtime still has model parsing disabled and has made no Codex turn/model call.

Passed evidence includes durable runtime/simulator work, automated migration/policy/session tests, native transport tests, real Spotify metadata/artwork, previous BOOT confirmation and user-confirmed manual setup notification. The notification says “Zero setup check”; it is **not** proof that an actual 45-minute automation fired correctly.

Open requirements include stable real link/reconnect/deduplication, full physical interruption/sleep-wake matrix and <10 s restoration after authenticated reconnect, installed rollback/permission retention, dispatch performance, complete CLI/API/schema audit and operational diagnostics/log rotation. Full Codex outcomes block full v0.2 acceptance. Use [release checklist](docs/evidence/2026-09-09-v02-release-checklist.md) with the newer failure corrections in the snapshot.

Measured subsets: installed status p95 about 0.177 ms, idle RSS 28.625 MiB, daemon crash recovery about 0.212 s before audio; a later playing-audio measurement gave p95 0.233 ms/RSS 30.625 MiB. These do not prove physical screen restoration, dispatch latency or stable networking.

## 7. Verification and recovery commands

Run from the repo, using preinstalled dependencies where possible. Do not deploy as a side effect of verification.

```sh
zero version
zero doctor
zero integrations list
zero session show

go mod download                       # only if dependencies need installation
make test                             # offline Go race + Python tests
ZERO_TEST_SOCKET="$HOME/Library/Application Support/ProjectZero/zero.sock" swift test --package-path apps/macos
bash tools/test-firmware.sh            # host protocol fixtures + ESP-IDF build; does not flash
python3 tools/release-gen.py --check
python3 tools/schema-gen.py --check
python3 tests/test_desk_layout.py      # compiles actual firmware renderer
```

Go module targets 1.25.0; ESP-IDF 5.5.2, WebSocket component 1.6.1, mDNS 1.9.1 are pinned. SDK/runtime lives under `.runtime/toolchains/esp-idf`; ESP Python used at `/Users/hemangdoshi/.espressif/python_env/idf5.5_py3.14_env/bin/python`. The Spotify audio tap requires macOS 14.2+. Firmware/renderer tests require the local ESP-IDF cJSON checkout. Tests are offline only after these dependencies are installed.

For SDK/API specifics: `npx ctx7@latest library '<official name>' '<specific question>'`, then `npx ctx7@latest docs '<returned ID>' '<question>'`; resolve first, at most three requests per question, report quota errors and suggest login/API-key setup rather than guessing. Never send secrets. Context7 sometimes did not index component-specific options; installed pinned Kconfig/source supplied the exact separate-TX-lock contract.

Authorized release workflow: build/sign with `python3 tools/build-macos.py`; preview `python3 tools/install-release.py upgrade --source .runtime/v02-build/Zero.app --dry-run`; execute only within the requested deployment scope. Match compatible host protocol first, then firmware, and retain backups. Review Keychain prompts locally.

**Firmware recovery protections:** verified full-flash backups are private, including `.runtime/recovery/zero-before-v02.bin` and its production recovery copy; original AuxDeck backup remains `.runtime/recovery/auxdeck-original.bin`. These contain provisioning/keys: never commit, print or upload their contents. Reverify checksum artifacts before a future flash. The routine upgrade writes only application offset `0x10000`; do not erase all flash or use README’s old full-region example casually. UART/serial opening resets this board even with DTR/RTS disabled, so account for that intentional interruption in evidence.

## 8. How to take over safely

1. Read these three root documents and the current user request. Check `git status`, installed versions and health without changing session state.
2. Build-7 is preserved in `486c465` with an explicit non-acceptance commit. Use the `codex/v03-native-app` worktree and do not sweep the primary checkout’s unrelated untracked files into this branch.
3. Execute the approved v0.3 plan checkpoint by checkpoint with tests before implementation and isolated development data. The current dirty checkpoint contains tested routing, acquire-once Sol operations, local voice and the pure bounded skill core. Next finish durable skill APIs/Codex approvals and packaging/diagnostics. Keep Luna fail-closed pending isolation. Physical delivery acceptance remains deferred until the package gate. Treat failed captures and unsupported Codex isolation as blockers even when software tests pass.
4. Update snapshot with exact outcomes/current dirty work, and reconcile this handoff before ending. Keep logs and long incident details in evidence files; never turn AGENTS.md into a running diary.

The AGENTS.md base is the community `multica-ai/andrej-karpathy-skills` guidance at commit `2c606141936f1eeef17fa3043a72095b4765b9c2`, adapted to agent-neutral naming. Upstream README declares MIT and explicitly invites copying/customization; no claim is made that Karpathy authored that repository.
