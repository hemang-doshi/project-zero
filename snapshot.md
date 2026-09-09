# Current working snapshot

Updated: **2026-09-10 00:17 IST**. Read [handoff.md](handoff.md) for durable
architecture and recovery context. Every agent must refresh both files after
substantive work.

## Current direction

Project Zero v0.3 is installed for the user's functional approval gate. Do not
begin the later visual-design pass until the user approves this fixing pass.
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
  branch `codex/v03-native-app`. Functional repair checkpoint: `c86a1ce`.
- Installed production: signed `~/Applications/Zero.app`, product/build
  `0.3.0`/`0.3.0-1`; protocol `0.1`, render schemas `0.1`/`0.2`, database level
  `2`. Latest rollback snapshot:
  `~/Library/Application Support/ProjectZero/recovery/1788979394527114000`.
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
  Project Zero is expanded in the sidebar with three exact-path Codex tasks;
  unmatched tasks remain in the collapsible Inbox. The inspector changes with
  task/project/inbox/attention/skills/activity context.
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
- UI node/delivery selection ignores the offline simulator and uses the newest
  physical trace. Unchanged Spotify observations no longer supersede display
  commands every two seconds.
- Firmware has one in-flight control, an eight-entry actual-size control queue,
  control-before-audio draining, explicit socket teardown/recreate, non-spamming
  Wi-Fi association, IPv4 mDNS endpoint use with `zero.local` certificate
  validation, no Wi-Fi power save, reliable result retry/ack and correlated
  render/result timing.

## Fresh verification

Passed on the committed repair tree and installed build:

- `make test` (Go race plus Python suite).
- `swift test --package-path apps/macos`: 25 tests, one environment-gated live
  test skipped in the normal suite.
- Firmware host tests and ESP-IDF 5.5.2 build; release/schema checks; renderer
  tests; installer tests.
- Signed bundle build, strict code-sign verification, upgrade dry-run and signed
  production upgrade with rollback snapshot.
- Installed doctor: audit/runtime healthy, ChatGPT, no API key, five models,
  FluidAudio 0.15.6 installed, physical node online, no Codex approvals.
- Native accessibility/UI inspection: Settings, model list, project tasks,
  contextual inspector, responsive shell, desk online/acknowledged.
- Full installed quit/relaunch: no new crash, voice model persisted, Codex and
  desk returned online.
- Physical socket recovery: after a deliberate five-second daemon outage, the
  node re-authenticated **3.986 s** after daemon restart. The measured cold boot
  in the same run authenticated at **9.523 s**.
- Exact final-firmware 50-command run: 50/50 acknowledged, zero failures or
  duplicates, all attempt 1; commit-to-render p95 **276.7 ms**, max **383.4 ms**;
  commit-to-result p95 **506.3 ms**, max **1,644.5 ms**; zero queue overflows.

## Remaining gates

- User functional approval of this installed fixing pass; do not start visual
  redesign before it.
- Luna repository/forbidden-sentinel isolation remains unproven, so Luna routing
  remains fail-closed even though the exact model is advertised.
- Bundled PCM accuracy, permission-denial/hotkey-conflict manual matrix and full
  signed rollback rehearsal remain release acceptance work. The basic physical
  microphone/transcription and persistence path has passed.

Do not claim the deferred design phase or Luna isolation complete. Do not erase
production history or device provisioning to simplify any follow-up.
