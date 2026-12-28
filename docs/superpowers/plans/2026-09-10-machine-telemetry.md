# Machine Telemetry Follow-up Plan (draft)

> **Status:** draft for owner review. Not started. Written 2026-09-10 after the Stitch cockpit delivery because the Runtime route honestly reports machine telemetry as unavailable: no backend projection exists.

**Goal:** Project the Mac's real machine state (CPU, memory, SQLite WAL/disk, daemon uptime/resource use) through the committed cockpit snapshot so the Runtime route can render truthful KPI cards instead of `Unavailable`.

**Architecture:** `zerod` samples host stats out-of-band and serves the latest sample as an explicitly timestamped, best-effort section of `GET /v0.1/cockpit`. Machine stats are ephemeral observation, never durable state: no migrations, no audit rows, no WAL writes on the sample path. Swift renders values with sample age and a stale threshold; nothing is extrapolated.

**Tech Stack:** Go 1.25 (`os`, `syscall`, `gopsutil`-free stdlib preferred — `syscall.Getrusage` for self RSS/CPU, `statfs` for disk; host-wide CPU/memory needs a decision, see open questions), existing snapshot/SSE plumbing, SwiftUI semantic cards.

## Global Constraints

- Sampling never blocks or slows the runtime mutation path; failures degrade to an omitted section, never an error.
- No new durable tables, migrations, or audit writes for telemetry.
- Values carry `sampled_at`; UI shows age and goes stale/uncertain past the threshold — never present a dead sample as live (same rule as node freshness).
- No microphone, process-list snooping beyond aggregate counts, or network telemetry. Host-wide CPU % and load average are the ceiling.
- Offline/unit tests only; no production daemon profiling as acceptance.

## Open design questions (ruling needed before Task 2)

1. Host-wide CPU/memory requires either `sysctl`/`host_statistics` via cgo (adds cgo to a cgo-free build — check `go env CGO_ENABLED` and the existing build tags first) or parsing `sysctl`/procfs-style output. Self-process stats (`getrusage`, statfs) are pure stdlib. Decide: self-only v1 (daemon RSS/CPU, disk free, WAL size, uptime) vs host-wide (adds load, per-CPU).
2. Sampling cadence and snapshot coupling: sample on snapshot fetch (simplest, no background goroutine, always fresh to ~fetch time) vs background 5–15 s sampler (smoother, but a new goroutine + mutex discipline + review surface). Recommendation: sample on fetch with a 2 s minimum interval cache.
3. Which Runtime KPI cards: `Machine CPU`, `Memory`, `Disk / WAL`, `Daemon uptime + RSS`. Exact card set and stale copy to be fixed against the anatomy spec's "explicit unavailable" rule.

## Tasks

- [ ] **Task 1: Backend machine-stats projection with tests.** New `core/runtime/machine.go` (+`machine_test.go`): pure-stdlib sampler returning a bounded struct `{sampled_at, cpu_self_pct?, rss_bytes, disk_free_bytes, wal_bytes, uptime_s}` (+ host fields only if Q1 says so). Tests prove bounded output, monotonic timestamps, and that sampler failure yields omission, not error. No caller changes yet.
- [ ] **Task 2: Snapshot field + stream domain.** Extend the cockpit snapshot with an optional `machine` section (omitted when sampling fails), covered by `updates_test.go`-style assertions that a machine sample does NOT emit a `runtime.changed` event on its own (ephemeral observation must not churn revision). Bump no protocol/migration versions (additive, display-only).
- [ ] **Task 3: Runtime KPI cards.** Replace the `Unavailable` machine-evidence copy in `RuntimeView.swift` with real cards showing value + sample age, stale treatment past threshold, accessibility labels. Extend `DeskRuntimeViewTests`-style projection tests: fresh sample renders, aged sample goes stale, omitted section renders unavailable. No new actions, no stock chrome.
- [ ] **Task 4: Verification + docs.** `go test ./core/runtime ./core/api`, `swift test --package-path apps/macos`, release build, `git diff --check`; record sampler cost (target: snapshot fetch p95 unchanged); update snapshot/handoff machine-telemetry lines.

## Acceptance

Runtime shows real CPU/memory/disk/WAL numbers with visible sample age, goes explicitly stale when aged, and stays silent-but-honest when sampling fails. No durable-state, performance, or privacy regression. No physical desk-display claim is made from these cards.
