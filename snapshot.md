# Current working snapshot

Updated: **2026-09-09 21:55 IST**. Read [handoff.md](handoff.md) for durable
architecture and recovery context. Every agent must refresh both files after
substantive work.

## Current direction

The user approved implementation of Project Zero v0.3 and then elevated a native
app memory blow-up to P0. The P0 is fixed and has fresh guarded evidence. Finish
the branch without installing production. Leave the physical display-band
investigation untouched.

The native macOS app is the primary cockpit; the menu is only a compact status,
approval and quick-control companion. Known Zero commands remain deterministic.
Luna is exact `gpt-5.6-luna` medium and stays disabled until adversarial isolation
is proven. Sol is exact `gpt-5.6-sol` medium for explicitly authorized registered
repository work. Codex authentication must be ChatGPT-backed; no API key,
pay-as-you-go route, silent fallback or automatic model call is allowed.

## Checkout and installed state

- Primary checkout: `/Users/hemangdoshi/Developer/project-zero`, branch
  `build/v0.2`. Build-7 transport work is preserved at `486c465` without an
  acceptance claim.
- Active implementation worktree:
  `/Users/hemangdoshi/Developer/project-zero/.worktrees/codex-v03-native-app`,
  branch `codex/v03-native-app`. The final implementation checkpoint is committed
  at `c3b10bb`; this snapshot/handoff reconciliation follows it.
- Source/build under test: product `0.3.0`, build `0.3.0-1`; protocol `0.1`,
  render schemas `0.1`/`0.2`, database level `2`.
- Installed production remains `0.2.0-7`. Read-only verification at 21:42 IST
  found only the production `zerod` (~30 MiB RSS) and `ZeroMenu` (~40 MiB RSS).
  A stray stable-memory development `ZeroApp` was found after acceptance because
  dev and production intentionally share a bundle identifier; it was terminated
  by exact executable path. No development process remained after the final check.
- Production data, history, Keychain authority, grants, signing identity and
  paired keys were not changed. No firmware was flashed.

## Implemented v0.3 state

- `zerod` now keeps one reliable control invocation in flight per node, drains
  control before audio, tears down and recreates a firmware WebSocket after
  overflow, and records correlated commit/send/render/result delivery traces.
- The owner Unix socket exposes snapshot/change long polling with a 1,024-change
  cursor ring, stale-cursor resync and bounded responses. The Swift client uses
  typed DTOs, retained command UUIDs and one idempotently started update loop.
- `ZeroApp` is a normal three-pane native window plus compact `MenuBarExtra`.
  It has project/inbox task hierarchy, activity/inspector views, approvals,
  H:MM:SS focus timing, explicit queued/offline delivery state, dark/light/system
  appearance and the approved composer/voice HUD.
- The supervised Codex 0.153.4 JSON-RPC bridge accepts ChatGPT auth only, verifies
  exact Luna/Sol availability, lists and paginates tasks, normalizes activity,
  preserves external-active read-only boundaries, exposes durable approvals and
  never reads Codex databases, rollout files, sockets or tokens directly.
- Routing is deterministic first. Explicit typed coding can start Sol; inferred
  or voice coding remains an editable proposal. Uncertain operations are never
  silently retried. Luna remains fail-closed pending the isolation gate.
- FluidAudio is pinned exactly to 0.15.6. Push-to-talk captures 16 kHz PCM only in
  memory, retains only the final transcript and auto-sends only exact reversible
  commands. Model download is explicit and cancellable.
- The bounded Hermes-derived skill loop includes only approved Phase-1 evidence,
  seeded split, constraint, benchmark, 12-turn budget, immutable SHA-256 artifact,
  scoped activation, promotion, lineage and rollback semantics. No Hermes runtime,
  provider, SessionDB, DSPy, OpenAI SDK, monitor or automatic run is included.
- Packaging now builds/signs `ZeroApp`, preserves identities, carries notices,
  supports v0.2 rollback compatibility, rotates bounded logs and expands doctor
  with Codex, billing, voice, change-channel, approval and delivery state.

## P0 memory incident

The isolated pre-release app reproduced the screenshot symptom: it exceeded
1,069,264 KiB RSS in about 12 seconds, with ~919.5 MiB resident `MALLOC_SMALL`
allocations. Sampling showed SwiftUI continuously rebuilding the `MenuBarExtra`
button because a per-second `TimelineView` lived in its label. It was not a local
LLM or FluidAudio model: no Project Zero voice model directory existed and no ASR
model was loaded.

The menu label is now static/event-driven; timers inside the opened menu/window
use a stable reference-date schedule. A fresh signed-bundle 120-second guard
peaked at **144.6 MiB**, below its 256 MiB kill ceiling. See
[memory evidence](docs/evidence/2026-09-09-v03-native-memory.md).

## Fresh verification and remaining gates

Passed on the final dirty tree: `make test`; 19 Swift tests with the live socket
test skipped in the normal run and then passed separately against an isolated
daemon; firmware host tests and ESP-IDF 5.5.2 build; release/schema generation
checks; actual-renderer layout tests; installer tests; signed bundle build and
strict code-sign verification; upgrade dry-run; live native online render; and
the 120-second memory guard. Isolated doctor reported audit VALID, ChatGPT auth,
no API key/pay-as-you-go, exact Luna/Sol, change cursor health, no pending Codex
approvals and FluidAudio models missing. Temporary acceptance data was moved to
Trash after all development processes exited.

Still required before production acceptance:

- Prove Luna cannot read registered repositories or forbidden sentinels; until
  then Luna stays visibly unavailable.
- Run bundled PCM accuracy plus physical microphone, permission, cancellation
  and global-hotkey checks after explicit local model acquisition.
- Flash an accepted build and run 50 alternating pause/resume commands with zero
  loss/duplicates, p95 commit-to-render-result <=1 s and max <=2 s.
- Run authenticated Wi-Fi interruption/reconnect with restoration <=10 s.
- Rehearse signed installation, installed-component checks, Keychain permission
  continuity and rollback before any production cutover.

Do not present host/simulator tests as physical desk acceptance. Do not install or
flash without a new explicit production step.
