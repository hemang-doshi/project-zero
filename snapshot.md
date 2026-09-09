# Current working snapshot

Updated: **2026-09-10 02:14 IST**. Read [handoff.md](handoff.md) for durable
architecture and recovery context. Every agent must refresh both files after
substantive work.

## Current direction

Project Zero v0.3 is installed at the functional approval gate. The fixing pass
is complete for the native app, Codex catalog, voice persistence, memory/CPU,
and current desk session. Do not begin the later visual-design pass until the
user approves this fixing pass.
Leave the physical display-band investigation untouched.

The native app is the primary cockpit; the menu is a compact companion. Known
Zero commands remain deterministic. Luna intent understanding stays exact
`gpt-5.6-luna` medium and fail-closed until its isolation gate is proven.
Conversation and execution model/effort are user-selectable from the exact live
Codex model advertisement, without fallback. Codex authentication is
ChatGPT-backed only; no API key or pay-as-you-go route is present.

## Checkout and installed state

- Primary checkout: `/Users/hemangdoshi/Developer/project-zero`, branch
  `build/v0.2`; preserved build-7 work is at `486c465`.
- Active worktree:
  `/Users/hemangdoshi/Developer/project-zero/.worktrees/codex-v03-native-app`,
  branch `codex/v03-native-app`. Current functional repair checkpoint:
  `045f73d`.
- Installed production: signed `~/Applications/Zero.app`, product/build
  `0.3.0`/`0.3.0-1`; protocol `0.1`, render schemas `0.1`/`0.2`, database level
  `2`. The installed bundle was built from `045f73d`. Latest rollback snapshot:
  `~/Library/Application Support/ProjectZero/recovery/1788986514734579000`.
- One production `zerod` and one `ZeroApp` are running. The app is open on the
  main command center. Production history, grants, database, paired keys,
  Keychain authority and signing identity were preserved.
- The physical ESP32-D0WD-V3 at `/dev/cu.usbserial-1420` has the matching v0.3
  application image flashed at app offset `0x10000`. NVS/provisioning were not
  erased. Private full-flash recovery remains under `.runtime/recovery` and must
  never be committed or printed.

## Functional repair state

- Settings opens as a native settings window. Dark/light/system appearance,
  fixed Luna-medium intent, all five live conversation/execution model choices,
  supported reasoning choices, ChatGPT/no-API-key status and local voice state
  are visible.
- Codex App Server launches automatically from the pinned 0.153.4 toolchain and
  currently advertises ChatGPT auth plus Astra, Sol, Terra, Luna and GPT-5.5.
  Snapshot hydration and task loading are independent. The client follows the
  bounded 100-item App Server cursor pages, deduplicates task IDs, and currently
  shows **247 tasks across 59 working directories**, including five Project Zero
  tasks. Unregistered Codex directories are visible as workspace groups but stay
  read-only and cannot inherit the focused Project Zero execution scope. App
  Server `notLoaded` is presented as **Idle**, not as a load failure.
- The three-pane shell uses responsive `NavigationSplitView` sidebars. Window
  close/reopen and full quit/relaunch work; the menu remains status/control only.
- FluidAudio 0.15.6 now recognizes the correct persistent cache
  `parakeet-unified-en-0.6b` and validates every required model asset. Startup
  checks installation without compiling/loading the 595 MiB model; the model is
  loaded lazily on first push-to-talk. A full installed quit/relaunch still shows
  **Local voice model ready**.
- The AVAudio tap no longer crosses MainActor isolation. A live 12-second
  push-to-talk capture stopped/transcribed without a new crash and created no
  PCM/WAV/CAF/M4A files. Two historical crash reports remain as evidence; the
  count did not increase after the fixes.
- The P0 72 GB fault was not a local LLM. It was a SwiftUI menu-label allocation
  loop plus separate voice/menu crashes. The current signed 120-second isolated
  memory guard peaked at **140.8 MiB** under the 256 MiB ceiling; installed
  relaunch RSS was **121.8 MiB**.
- A separate daemon CPU fault was traced to the 100 ms delivery poll scanning
  61,923 historical invocation rows. Dispatch queries now drive from the bounded
  outbox first, enforced by a query-plan regression test. The installed daemon
  sampled at **0.4% CPU / 35 MiB RSS** after the fix.
- UI node/delivery selection ignores the offline simulator and uses the newest
  physical trace. Unchanged Spotify observations no longer supersede display
  commands every two seconds.
- Changed Git observations now have a regression test proving the newest branch
  and dirty state replace the pending desk render. Live Codex App Server
  connect/start/complete/offline events similarly update the desk to
  READY/RUNNING/OFFLINE without persisting transcript state or rerendering on
  every item delta.
- Firmware has one in-flight control, an eight-entry actual-size control queue,
  control-before-audio draining, explicit teardown for Wi-Fi/overflow, SDK
  socket auto-reconnect for ordinary transport loss, IPv4 mDNS endpoint use with
  `zero.local` certificate validation, no Wi-Fi power save, reliable result
  retry/ack and correlated render/result timing. Focus state and elapsed time are
  centered by measured glyph width.

## Fresh verification

Passed on functional repair checkpoint `045f73d`:

- `make test` (Go race plus Python suite).
- `swift test --package-path apps/macos`: 28 tests, one environment-gated live
  test skipped in the normal suite.
- Firmware host tests and ESP-IDF 5.5.2 build; release/schema checks; renderer
  tests; installer tests.
- Signed bundle build, strict code-sign verification and real upgrade health
  check. Production history, grants, paired keys, voice assets and rollback data
  were preserved.
- Firmware app-only flash at `0x10000` hash-verified image
  `50a7fb03f5a47d1fe15e5ab0dcc841b3cb5a8bc7867eaee672510972c7d7a373`.
  It booted to authenticated online at 8.032 seconds and reported zero queue
  overflows before the diagnostic monitor was closed.

## Remaining gates

- User functional approval of the installed fixing pass; do not start visual
  redesign before it.
- The exact automatic daemon-outage reconnect plus 50-command physical latency
  gate remains unaccepted. Repeated daemon upgrades exposed intermittent ESP32
  TLS reconnect churn; a USB reset restored authenticated online operation with
  zero queue overflows. Do not represent reset recovery as automatic reconnect
  acceptance.
- Luna repository/forbidden-sentinel isolation remains unproven, so Luna routing
  remains fail-closed even though the exact model is advertised.
- Bundled PCM accuracy, permission-denial/hotkey-conflict manual matrix and full
  signed rollback rehearsal remain release acceptance work. The basic physical
  microphone/transcription and persistence path has passed.

Do not claim the deferred design phase or Luna isolation complete. Do not erase
production history or device provisioning to simplify any follow-up.
