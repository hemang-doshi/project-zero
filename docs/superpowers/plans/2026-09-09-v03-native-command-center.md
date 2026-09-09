# Project Zero v0.3 native command center implementation plan

Approved 9 September 2026. Execute with one agent, test-driven changes, and the preserved build-7 investigation as the baseline. The approved visuals are in `../specs/2026-09-09-v03-native-command-center/finalized.html`.

## Goal and boundaries

Ship the native macOS cockpit, restore acknowledged sub-second desk delivery, reuse the existing ChatGPT-backed Codex login for Luna/Sol routing, add local push-to-talk transcription, and implement the bounded Hermes-derived skill-improvement loop. `zerod` is the only state, delivery, routing, approval, and lineage authority. The app talks only to `zerod`; Codex App Server is the model runtime; FluidAudio is local ASR.

- Product/build: 0.3.0 / 0.3.0-1. Keep protocol 0.1, render 0.2, database 2.
- macOS 14+, Apple Silicon, Swift 6, Go 1.25; FluidAudio exactly 0.15.6; Codex App Server 0.153.4 v2.
- Luna `gpt-5.6-luna` medium; Sol `gpt-5.6-sol` medium; never substitute.
- Accept only ChatGPT-backed Codex auth. No API key, pay-as-you-go fallback, automatic model calls, Hermes runtime, or continuous monitor.
- Preserve production history, grants, keys, signing identity, rollback data, and the physical display-band boundary. Develop with isolated data and never start a second production daemon.

## Interfaces

Add snapshot/change long polling (`GET /v0.1/ui/snapshot`, `GET /v0.1/ui/changes?after=<cursor>&wait_ms=25000`), Codex thread list/detail, and skill candidate list/detail. `UISnapshot` covers release, focus, projects, nodes/delivery, approvals, Codex account/models/tasks, and skill suggestions. `UIChange` has a monotonic in-memory cursor, a 1,024-entry ring, stale-cursor resync, and session/node/delivery/approval/Codex-thread/Codex-turn/skill-candidate event kinds.

Add idempotent operations for Codex thread start, turn start/steer/interrupt, approval response, and skill evolution start/activate/reject/rollback/global promotion. Persist only bindings, approval state, evidence references, candidate metadata, and lineage; Codex owns transcripts and tool history.

Routing returns route, exact model or none, medium/none reasoning, optional registered project, deterministic operation or bounded coding prompt, and confirmation requirement. Deterministic commands bypass models. Explicit typed `Codex` coding imperatives can start Sol; inferred coding requests require confirmation; voice coding requests always remain editable.

## Execution checkpoints

1. Preserve the unresolved v0.2 build-7 work, create `codex/v03-native-app`, copy the approved design, ratify this spec/plan, and verify Go, Swift, schemas, renderer, installer, and firmware baselines.
2. Repair delivery with one control invocation in flight per node, matching-result/deadline/disconnect release, control-before-audio ordering, firmware-requested real WebSocket teardown/reset after overflow, render timing results, and correlated delivery traces. Unit/host/simulator tests precede the physical 50-command and reconnect gates.
3. Add `core/updates`, authoritative post-commit publication, 25-second owner-socket long polling, bounded responses/pages, typed Swift DTOs, and a `ZeroAPIClient` actor. Replace two-second snapshot polling with hydration plus changes; preserve command UUID uncertainty semantics.
4. Replace the menu-only scene with `ZeroApp`: normal SwiftUI window plus compact `MenuBarExtra`, preserved bundle/LaunchAgent identity, three-pane project-first shell, Inbox/attention/task hierarchy, narrative activity, collapsible inspector, focus strip, design tokens, persisted appearance, H:MM:SS, window reopening, and explicit saved/waiting-for-desk state.
5. Add a bounded, supervised JSON-RPC 2.0 Codex App Server client. Initialize and verify account/models; reject API-key auth; list/read/paginate tasks; group by exact registered cwd; normalize activity; keep externally active tasks read-only; use deterministic fake-process tests; never inspect Codex private storage directly.
6. Implement deterministic/Luna/Sol routing. Luna receives an empty private cwd, no project context/tools/capabilities/environment/network, approval never, and read-only sandbox; any forbidden item disables Luna until restart. Production enablement requires adversarial isolation proof. Sol is selected-project workspace-write, network-off by default, approval-routed, ownership-aware, cancellable, and never automatically retried after uncertainty.
7. Add `ZeroVoice` with FluidAudio 0.15.6 `StreamingUnifiedAsrManager`, explicit cancellable model acquisition under Application Support, AVAudioEngine 16 kHz in-memory PCM, Option-Space Carbon hotkey, in-app mic, nonactivating HUD, final-transcript-only retention, and deterministic reversible auto-send only.
8. Port the bounded Phase-1 Hermes evolution contract only. Require five evidence records across three Zero-owned tasks including two corrections; explicit start approval; 12-turn cap; single concurrency; deterministic splits; zero critical regressions and at least 10-point holdout improvement; immutable SHA-256 versions; separate activation/global approvals; project isolation and rollback.
9. Package 0.3.0-1: generate metadata, build/sign `ZeroApp` plus FluidAudio resources/licenses and microphone usage, upgrade from `ZeroMenu` while preserving rollback, extend doctor diagnostics, rotate/redact logs, and update install/development/recovery/privacy/acceptance docs.

## Acceptance

Run `make test`, `swift test --package-path apps/macos`, `bash tools/test-firmware.sh`, release/schema generation checks, desk-layout tests, and installer tests. With isolated data, verify native light/dark/window/menu/timer/accessibility behavior; ChatGPT auth and exact model availability; task lifecycle and approvals; Luna isolation; local voice and transcript-only storage; the complete fixture skill-evolution lifecycle; physical 50-command latency and reconnect matrix; signed upgrade, installed versions, restart, and rollback. Production installation occurs only after every relevant gate passes. Unsupported Codex boundaries and physical failures remain visibly blocked.

## Deferred

TTS, Codex realtime audio, phone/remote UI, work-Mac discovery, display-band diagnosis, general Hermes functionality, automatic evolution, model fallback, and API-key billing.
