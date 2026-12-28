# Stitch Screen Anatomy

**Purpose:** implementation reference for the native SwiftUI page lanes

**Source set:** `assets/stitch/project-zero-cockpit-interface/manifest.json`, its six local PNG/HTML pairs, and `app-icon/project-zero-app-icon.png`

This inventory describes what is actually present in the downloaded Stitch assets. It does not make the exported HTML a product specification for data or authority. The production app must keep the architecture and truthfulness rules in `2026-09-10-stitch-cockpit-design.md`: `zerod` owns Project Zero state, the Project Zero-owned Codex app-server owns Codex activity, and unavailable facts or actions receive an honest empty/disabled state.

## Evidence notation and fidelity boundary

- **PNG** means the state is visibly present in the rendered screenshot. A PNG proves composition, relative hierarchy, density, color, and the initial visible state, but not behavior outside that frame.
- **HTML** means the paired source encodes the copy, DOM hierarchy, responsive utility, control label, or demo transition. The HTML is evidence for presentation anatomy, not an implementation to embed.
- **Cockpit contract** means the native application design intentionally adapts the reference to real runtime/Codex state or accessibility. These adaptations are not claims about Stitch.
- Sample host names, versions, PIDs, counts, prices, tokens, paths, policies, nodes, hashes, timestamps, mission IDs, model names, and command output below are **reference fixture copy**. They must not be hard-coded as live facts. Render the corresponding real model value or a plainly labelled unavailable/empty state.
- The HTML contains prototype-only `alert`, `prompt`, `confirm`, DOM removal, timeout, and fabricated-row scripts. Those scripts demonstrate feedback shape at most. They do not authorize simulated production behavior.

The manifest records Stitch source dimensions while the downloaded PNGs are scaled previews:

| Screen ID | Cockpit route | Manifest title | PNG / decoded size | Paired HTML |
| --- | --- | --- | --- | --- |
| `a6626f710995451cbba0e99e714d36e2` | Desk / overview | Project Zero — PostHog Desktop Edition | `project-zero-posthog-desktop-edition.png` — 512×423; manifest 2560×2116 | `project-zero-posthog-desktop-edition.html` |
| `a7ba325ab5c348e0a11e6f49db8ee2bd` | Runtime | The Desk — System Cockpit (PostHog Edition) | `the-desk-system-cockpit-posthog-edition.png` — 387×512; manifest 2560×3386 | `the-desk-system-cockpit-posthog-edition.html` |
| `54e4c9d5ca734e65b29d04603259d302` | Network | Network — Spatial Topology & Node Authority | `network-spatial-topology-node-authority.png` — 346×512; manifest 2560×3784 | `network-spatial-topology-node-authority.html` |
| `d3c4b7010ccb45abb846dd31b5ed7429` | Flight Recorder | Flight Recorder — Dense Event & Evidence Explorer | `flight-recorder-dense-event-evidence-explorer.png` — 467×512; manifest 2560×2806 | `flight-recorder-dense-event-evidence-explorer.html` |
| `fa7ffe31fd43480eafbcc1f0b1cad4c2` | Airlock | Airlock — Boundary & Egress Approvals | `airlock-boundary-egress-approvals.png` — 353×512; manifest 2560×3710 | `airlock-boundary-egress-approvals.html` |
| `59e453ad8df940a78c8f92c1172107da` | Zero Bot | Zero Bot — Project Chat & Live Execution Workspace | `zero-bot-project-chat-live-execution-workspace.png` — 512×440; manifest 2560×2198 | `zero-bot-project-chat-live-execution-workspace.html` |

All paths above are relative to `assets/stitch/project-zero-cockpit-interface/screens/`. Hosted URLs stay in `manifest.json` for provenance only.

## Shared desktop and workstation anatomy

### Layer stack

The six screenshots share a recognizable five-layer system:

1. A muted grass-green desktop fills the window with a dark, low-contrast 24-pixel dot grid. The overview export is an earlier variant with a coarser 40-pixel dot grid.
2. A fixed cream or translucent-white global bar carries the Z0 mark, Project Zero name/version, global section links, local-host status, an orange action, and a circular account glyph.
3. Narrow icon rails float against the green field. The left rail is operational navigation; the right rail is tools/places. The yellow or orange item marks the current/high-authority destination.
4. A centered cream/white workstation has a soft but deep shadow, 12-pixel corner radius, thin dark border, a 32-pixel green-gray frame band, and a cream internal route strip.
5. Dense cards, tables, inspectors, tags, and code/evidence blocks live inside the workstation. A small advisory floats over the lower-right desktop and a low-contrast footer closes most long pages.

The PNGs show the workstation as the focus and keep the green environment visible on every side. The HTML for the five later screens caps the workstation at `63.75rem` (1020 CSS pixels), reserves about 80–96 pixels for each rail at wide widths, and applies 24–32 pixels of page padding. The overview uses a wider 1720-pixel, 12-column canvas with one column per rail and ten for the workstation.

### Global navigation and rails

The repeated global bar copy is:

- Brand: `Z0`, `Project Zero`, and either `v0.24.1-posthog` or the Runtime screen's `node` badge.
- Host capsule: `macbook-pro.local`, `pid: 4109`, `100% local`.
- Global links: `Runtime`, `Enclaves`, `Airlock`, `Topology`, `Synapse`, `Logs`, `Docs`.
- Primary action: `Dispatch Mission`; trailing circular person glyph.

The repeated internal route strip is:

- `Desk`, `Mission Control`, `Network`, `Flight Recorder`, `Airlock`, `Topology`, `Switchboard`, `The Lab`.
- Zero Bot adds `Zero Bot / Chat` as the selected final item.
- The right side says `Storage: Local SQLite (Sync OK)` on Network, Flight Recorder, and Airlock. Runtime uses `LOCAL_STORAGE_PERSISTENT`.

The left environment rail uses compact icon tiles with short labels:

- `Desk`, `Mission`/`Mission Control`, `Network`, `Recorder`/`Flight Recorder`, `Airlock`, `Archive`, `Surface`/`Work Surface`.
- The overview variant adds `Spore Bus`, `Enclaves`, `Telemetry`, and a red `Zero Bot` tile.

The right environment rail uses:

- `Z0 Core`, `Switch`/`Switchboard`, `The Lab`, `Machines`/`Machine Room`, `Zero Bar`, `Compost`.
- The overview variant instead exposes `Arch`, `Changelog`, `Ecosystem`, `Circadian`, `Compost`, and a yellow `Project Zero` launcher.

**Cockpit contract:** the native route order is Desk, Runtime, Network, Flight Recorder, Airlock, Zero Bot. Use the Stitch rails as the spatial/navigation language, but do not expose unsupported destinations as working controls. An unsupported reference destination may be omitted or represented as a non-actionable, explicitly unavailable place; it must not navigate to fabricated content.

### Window frame and route chrome

- The frame band is 32 pixels high in HTML. Later screens use actual red/amber/green 12-pixel traffic dots (`#ff5f56`, `#ffbd2e`, `#27c93f`); the overview uses muted gray dots.
- The centered frame title is monospaced, normally `zero-runtime-os — 0.24.1-local-node — authoritative`; the overview omits `— authoritative`.
- Minimize, maximize, and close glyphs are visible at right. In the native app these are decorative interior framing only; real window ownership remains with macOS.
- The internal route strip is cream and horizontally scrollable. The selected route is orange with white text; unselected routes have brown-gray text and a subtle hover fill.

### Color tokens

The five detailed HTML references share one Tailwind token set. Use these as visual anchors, not as an excuse to reproduce web styling machinery:

| Role | HTML token / value | Visible use |
| --- | --- | --- |
| Desktop | `desktop-grass #8c9e82` | Outer environment |
| Dot field | rgba dark green or Runtime `#7a8c70` | 1.25–1.5 px dots on a 24 px grid |
| Window frame | `#ced8c4` | Narrow frame/title band |
| Navigation cream | `#f3ecdf` | Global and internal navigation strips |
| Canvas tan | `#e9e3d7` | Neutral pills and inset labels |
| Card cream | `#faf8f5` | Major cards and chat/terminal surfaces |
| Primary surface | `#ffffff` | Workstation, elevated cards, inputs |
| Low containers | `#f3f3fa`, `#ededf4`, `#e7e8ee`, `#e2e2e9` | Toolbars, neutral chips, table rows, code wells |
| Ink | `#191c20` | Main text |
| Secondary ink | `#5c4038` | Supporting copy |
| Border | `#ded7ca` | Navigation and card separators |
| Authority orange | `#f54e00`; hover `#e04700`; dark edge `#a83300` | Selected route, main actions, active progress |
| Marker yellow | `#f7df94`; stronger `#feb22b` | Highlights, selected neutral range, privileged node |
| Healthy green | `#10b981`; pale `#d5e8c9` | Live/verified/allowed/success |
| Error red | `#ba1a1a`/`#dc2626`; pale `#ffdad6` | Quarantine, destructive actions, held state |
| Informational blue | `#3b82f6` | Hardware/capability and syntax accents |

The overview uses close but slightly different values: `#f15b22` orange, `#e58319` amber-orange buttons, `#f4f5ef` cream, `#bbf2f6` blue highlighter, and `#fde047` yellow highlighter. For a coherent native product, the detailed-screen token set should be canonical while preserving the overview's blue/yellow marker treatment.

### Typography and density

- The detailed HTML specifies Inter for display/body and JetBrains Mono for evidence/code. In SwiftUI, match the hierarchy with the system sans and system monospaced design unless those font files become explicit bundle assets.
- Detailed type scale: 42/48 extra-black hero, 30/34 compact hero, 24/30 extra-bold section heading, 20/26 bold subsection, 18/28 medium lead, 14/22 body, 13/16 semibold label, 12/18 body-small, 11/16 semibold or monospaced evidence, and 9/12 uppercase micro-label with 0.04 em tracking.
- Tables and machine evidence are intentionally dense at 9–12 pixels in the HTML. Native implementation should preserve relative density while honoring macOS Dynamic Type/accessibility scaling rather than fixing illegible pixel sizes.
- Headings use tight negative tracking. Evidence uses monospaced numerals, paths, IDs, hashes, versions, timestamps, status codes, and command output.
- The spacing scale is 4, 8, 16, 24, and 40 pixels. Most cards use 12-pixel radii; inner wells and buttons use 4–8 pixels. Page sections commonly have 24-pixel gaps; card padding is 12–24 pixels.

### Card and evidence grammar

- KPI cards start with an uppercase micro-label and icon, then a bold number/state, supporting text, and often a lower inset status strip.
- Section cards use a tinted toolbar/header and white or cream body. Shadows separate cards more often than hard outlines.
- Statuses are never color alone: examples pair dots/icons with `ACTIVE`, `QUARANTINE`, `PASS`, `SYNCED`, `STREAMING`, `FAIL-CLOSED`, or `Pending`.
- Tables have sticky-looking tinted headers, monospaced cells, compact tags, hover rows, and horizontal overflow rather than column truncation.
- Inspectors pair selected list/table state on the left with full evidence on the right. Raw payload/code blocks use a softly gray/cream well, syntax color, selectable monospaced content, and horizontal overflow.
- Advisories are small fixed cards with a yellow icon tile, bold title, one or two lines of copy, and a close glyph.

### Custom-control state matrix

| State | Evidence in PNG/HTML | Native implementation cue |
| --- | --- | --- |
| Resting primary | Orange fill, white bold label, 2–3 px dark lower edge/shadow | Semantic `Button` under `ZeroButtonStyle`, never native bezel |
| Hover | Orange darkens; neutral surface gains a darker container; rail tile lifts/scales about 1.05 | Color/border/elevation transition; no layout shift |
| Pressed | HTML translates the control downward about 2 px and reduces tactile shadow | Brief offset/elevation reduction; Reduce Motion changes only color/border/opacity |
| Selected route | Orange fill and white bold text | Selected trait plus orange fill |
| Selected neutral tab/range | White raised tile with orange text, or marker-yellow tile | Border/elevation and text/icon change in addition to color |
| Selected row/thread | Pale red/orange row for quarantine, cream/nav fill for active thread | Preserve selection highlight and expose selection value |
| Focused field | White field with a two-pixel translucent orange ring | Explicit keyboard focus ring; HTML does not evidence button focus, so use cockpit accessibility contract |
| Live/in progress | Green or orange dot with pulse/ping; progress bar and numeric percent | Accompany animation with text; suppress pulse under Reduce Motion |
| Paused recorder | HTML demo changes `Pause Recording` orange to yellow `Resume Recording` | Only show after real stream state changes |
| Expanded/collapsed | Zero Bot reasoning starts expanded with `expand_less`; script toggles content and glyph | Disclosure control owns accessible expanded state |
| Disabled | Not visibly demonstrated in any PNG and not encoded as a disabled control | Cockpit contract: lower contrast, retain label/reason, block action semantically |
| Destructive | Solid red with white label (`Deny & Purge Buffer`) | Exact target/ID must remain visible; no broad destructive action |

### Responsive and overflow evidence

There is only one PNG per route, so compact composition is **HTML-only evidence**:

- The global section nav disappears at the HTML `lg` breakpoint; the host capsule disappears before `xl`; the global primary action disappears below `sm` on most detailed screens.
- Both environment rails disappear below `md`. The central workstation expands into the reclaimed width.
- Multi-column page regions use one column first, then two/four KPI columns, then 12-column splits at `lg`. The Zero Bot three-column surface stacks into one column below `lg`.
- Hero/action rows and approval footers switch from vertical to horizontal at `sm`/`md`/`lg` depending on the route.
- Route strips, tables, raw JSON, terminal output, and diffs explicitly use horizontal scrolling. Thread/chat regions use bounded vertical scrolling. The outer body hides accidental horizontal overflow.
- Long path/domain/title content is selectively truncated, while payloads/hashes use wrap or horizontal scroll. Do not hide a required target or approval ID behind truncation without an inspector/tooltip/accessibility value.
- Footers stack vertically at compact widths.

## Route: Desk / overview

**Asset ID:** `a6626f710995451cbba0e99e714d36e2`

**PNG composition:** a wide, shallow landing/workstation view. The center window is much wider than the other references. The upper half is a 7/5 hero split; the lower half is a three-tab showcase with a 7/5 incident/explanation split. Both rails remain visible.

**HTML hierarchy and visible fixture copy:**

1. Brand block: `Project Zero`.
2. Hero headline: `Make your runtime completely self-governing`, with `self-governing` on a blue highlighter.
3. Lead: `Project Zero already enforces strict isolation and deterministic state. Now it synthesizes and executes code across local enclaves with zero cognitive friction.`, with `zero cognitive friction` on yellow.
4. Proof line: `Join 12,000+ autonomous agents & nodes actively running on Zero.`
5. Elevated setup card: `Deploy ⚡ for local core`; checklist `99.8% deterministic execution rate`, `Sub-millisecond IPC wire latency (< 0.42ms)`, `Local airlock enclaves quarantine outbound LLM leaks`; actions `Initialize Core` and `Install with CLI`.
6. Tab row: `Ask Project Zero anything`, selected `Airlock Egress Intercept`, `Realtime Telemetry & KPIs`.
7. Selected incident panel: `Thread #quarantine-84f9`, `11:42:01 UTC`, actor `executor-alpha`, `PID 4109`, outbound target `api.openai.com/v1/chat`, `Airlock Intercept Triggered`, `Enclave Locked`, `Quarantined 1,420 tokens containing Project Zero AST metadata.`, nonce/origin, `API key leak neutralized before wire socket flush.`, and `Lease Blocked #2804`.
8. Incident actions: `Inspect AST`, `Purge Buffer`.
9. Explanation: `Project Zero in 🛡️ Airlock Boundary`, `Enforce cryptographic consensus before code runs`, supporting `@zerod` copy, and `Explore Airlock security architecture →`.
10. Advisory: `Deterministic runtime advisory`, local WAL/no third-party cloud copy, and `(The machine is the interface; the evidence is the truth.)`.

**Interaction evidence:** only the overview advisory dismiss button removes itself. The demo script shows alerts for the first and third showcase tabs; it does not actually switch their panels. `Initialize`, install, inspect, purge, and architecture links have no implemented product flow in this export.

**Cockpit adaptation:** retain the hero/setup/showcase composition as the Desk's glanceable summary, but replace promotional counts and fabricated incident values with active project, focus session, runtime transport, attention, delivery, and active Codex facts. The selected showcase may be the highest-priority real attention item. If none exists, show a designed empty state in the same frame.

**Acceptance checklist:**

- [ ] Wide layout reads as hero left / elevated status-action card right, then tab strip / orange-framed evidence showcase.
- [ ] Blue and yellow marker highlights survive without making the overall product palette inconsistent.
- [ ] Both rails and the green environment remain visible at wide width; they collapse per shared compact rules.
- [ ] Selected tab has orange continuity with the showcase border and remains keyboard/VoiceOver selectable.
- [ ] No fixture claim such as `12,000+`, `99.8%`, `0.42ms`, `PID 4109`, or `1,420 tokens` is presented as live without model evidence.
- [ ] Empty/offline states preserve the composition instead of inserting fake incidents.

## Route: Runtime

**Asset ID:** `a7ba325ab5c348e0a11e6f49db8ee2bd`

**PNG composition:** the tallest dashboard-style Desk reference. A compact daemon strip precedes a large highlighted headline, command/quick-dispatch surface, four KPIs, then a 7/5 dashboard split. The left stack holds missions and chronological activity; the right stack holds an amber observation, topology, and machine telemetry.

**HTML hierarchy and visible fixture copy:**

1. Daemon strip: `Runtime Daemon: 100% Deterministic Local Mode`, `pid: 4109`, `WAL Encrypted`, `0ms Cloud Ingress`.
2. Headline: `Local Personal Runtime: Authoritative & Operational`, with `Authoritative` on a rotated amber marker. Supporting copy mentions Apple M-Series, no external dependencies, SQLite replication, and fail-closed socket airlock.
3. Intent field fixture: `Audit outbound token payloads in Airlock and verify cold SQLite hash`; shortcut `⌘K`; action `Resolve Intent`.
4. Quick dispatch chips: `Sync SQLite WAL`, `Verify Airlock Leases`, `Inspect Executor-Alpha`, `Consensus Graph Delta`.
5. KPI row:
   - `Active Missions`, `100% LOCAL`, `3 Running / 1 Blocked`, `Ring-0 autonomous dispatch`.
   - `Executors & Mesh`, `6/6 OK`, `6 Healthy / 0 Fault`, worker-pool labels `alpha`, `beta`, `gamma`, `causal-01`.
   - `Airlock Intercept`, `FAIL-CLOSED`, `2 Quarantined`, `api.anthropic.com • raw AST`.
   - `Cloud Avoidance`, `96% LOCAL`, `$0.42 / $14.20 Saved`, `38,910 tokens synthesized in-node`, `llama.cpp`, `104.2 t/s`.
6. `Missions Requiring Attention & Active Goals`, `4 TOTAL`:
   - `NEEDS INPUT #108`, `Audit Outbound AST Payloads in Airlock Egress`, `Quarantined`, target, reason, hash, `Scrub & Revoke`, `Approve Leased Token`.
   - `RUNNING #104`, `Sync Local WAL SQLite to Encrypted Cold Archive`, `74% Complete`, executor and throughput.
   - `PLANNING #112`, `Compile Rust Native Binary for Terrarium Sensor Node`, `Queued`, and the `riscv32imac-unknown-none-elf` lock.
7. `Chronological Flight Activity` with `Live Feed`; columns `Timestamp`, `Channel`, `Actor / Worker`, `Hash / Scope`, `Outcome`; sample `airlock.egress`, `wal.commit`, `synapse.ast`, `ipc.socket` rows with `QUARANTINE`, `PASS`, `INDEXED` outcomes.
8. Amber `Observation ⚡ #042`, `Proactive Advisor`: `Egress Intercepted on Executor-Alpha`, redacted items, `Dismiss`, `Review in Airlock`.
9. `Node Topology Mesh`, `3 PEERS SYNCED`: `This Mac (Host Authority)`, `DESK-DISPLAY-01`, `Sensor [Terrarium-04]` with connection/latency sublabels.
10. `Machine Room Telemetry`: CPU, RAM, SQLite WAL, cloud telemetry, deterministic seed, and `VERIFIED`.

**Interaction evidence:** HTML quick chips fill and focus the intent input. `Resolve Intent` cycles through `Resolving...` and `Dispatched` using timeouts. Mission approval fades/disables the fixture card and raises an alert; revoke hides it. `Live Feed` prepends a fabricated `wal.checkpoint` row. These are visual prototypes only.

**Cockpit adaptation:** command actions must use the existing idempotent Project Zero command surface; mission/approval controls must use exact real IDs and supported actions. KPIs derive from the cockpit snapshot. The right observation can be a real attention summary; the activity table uses bounded durable evidence.

**Acceptance checklist:**

- [ ] Daemon strip, marked headline, intent surface, four KPI cards, and asymmetric 7/5 evidence dashboard are visually present.
- [ ] The attention card emphasizes exact status/target/evidence before any action.
- [ ] Running work uses both numeric progress and state copy; queued/blocked/offline are visually distinct.
- [ ] Activity rows horizontally scroll at compact width rather than silently dropping columns.
- [ ] Topology and telemetry show only fields projected by the runtime model; missing metrics receive explicit unavailable copy.
- [ ] Resolve/approve/revoke/refresh never reproduce the HTML's timeout, alert, DOM removal, or fabricated event behavior.

## Route: Network

**Asset ID:** `54e4c9d5ca734e65b29d04603259d302`

**PNG composition:** title/actions, four KPI cards, a large topology section, then a full-width lease matrix. The topology uses a three-column wide grid: the authority host spans two columns, display occupies the third, and sensor/worker/archive form the next row.

**HTML hierarchy and visible fixture copy:**

1. `Network: Spatial Topology & Node Authority`, marker `This Mac: Authoritative Ring-0 Node`, and local-first topology description.
2. Header actions: `Scan USB/TB4 Bus`, primary `Register Node`.
3. KPI row:
   - `TOTAL NODES`, `5 Connected`, `1 Host • 2 Peripherals • 2 Daemons`, `CLUSTER HEALTH OPTIMAL`.
   - `MESH LATENCY`, `0.12 ms`, `Direct IPC • Shared POSIX Mem`, `MAX JITTER ±0.014ms`.
   - `AUTHORITY STATE`, `100% Sovereign`, `Zero Public Relay Dependencies`, `MODE FAIL-CLOSED (ED25519)`.
   - `CAPABILITY LEASES`, `14 Active`, `Cryptographic Token Grants`, `EXPIRING < 1H`, `0 LEASES`.
4. `Spatial Topology Grid`, `REALTIME DAG SYNC`; legend `Authoritative Ring-0`, `Sandboxed Daemon`, `Hardware Bus`.
5. Authority card: `MacBook Pro`, `THIS MAC`, `ACTIVE AUTHORITY`, OS/hardware/Ring-0 subtitle, `120 Hz Deterministic Tick`, IPC/latency/key enclave/leases, five capability chips, ED25519 signature, `Inspect Keystore`, `Transfer Authority`.
6. Node cards:
   - `DESK-DISPLAY-01`, `Metal Canvas Framebuffer`, `SYNCED`; direct TB4/Metal link, latency, 60 Hz, display capabilities, `Configure Buffer`.
   - `Sensor [Terrarium-04]`, `USB-UART Environmental`, `STREAMING`; device path, latency, throughput, telemetry capability, `Inspect Packets`.
   - `Worker [Executor-Alpha]`, `Rust Enclave • PID 4109`, `ENCLAVED`; socket path, IPC latency, memory, `ast.parse`/`sqlite.wal.write`, `View Enclave Leases`.
   - `Archive [NVMe Shard]`, `Cold Storage Node`, `SEALED`; WAL size, latency, AES-GCM state, append/Merkle capabilities, `Verify Merkle Root`.
7. `Capability Grant Matrix & Audit Trail`; explainer, `Export Ledger`, destructive `Revoke All Remote Leases`; columns `Source Node`, `Target Node`, `Capability Scope`, `Expiry`, `Status`, `Merkle Audit Hash`, `Action`. Four sample `ALLOWED` leases and one expired `INTERCEPTED` lease are shown.
8. Visible success toast: `Success`, `Operation executed deterministically.`

**Interaction evidence:** the HTML can show timed toasts for a bus scan and node registration; registration uses a browser prompt. Authority transfer and revoke-all use browser confirmation. Packet inspection and keystore/buffer actions are alerts. Merkle verification is a toast. None performs a real node or lease operation.

**Cockpit adaptation:** list only registered nodes/profiles/capabilities from the snapshot. Treat “rendered” as unavailable unless protocol evidence proves it. Unsupported scan, register, transfer, configure, or revoke operations must be omitted or disabled with a reason, not emulated with a toast.

**Acceptance checklist:**

- [ ] Authority is spatially dominant and status is expressed with label, icon/dot, and color.
- [ ] Real nodes retain the host/display/sensor/worker/archive card grammar without forcing nonexistent node types.
- [ ] Capability chips and lease rows preserve exact source, target, scope, expiry, status, and evidence hash where provided.
- [ ] The matrix horizontally scrolls and never truncates the action target into ambiguity.
- [ ] No scan, registration, authority transfer, or bulk lease revocation appears enabled without a matching backend primitive and explicit authorization.
- [ ] Delivery wording distinguishes connected/seen/delivered/rendered according to actual protocol evidence.

## Route: Flight Recorder

**Asset ID:** `d3c4b7010ccb45abb846dd31b5ed7429`

**PNG composition:** a broad evidence explorer. The header and three operations sit over four KPI cards, a full-width filter scrubber, then a 7/5 table-and-inspector split. The selected quarantine row is tinted and drives the right evidence card.

**HTML hierarchy and visible fixture copy:**

1. `Flight Recorder: Chronological Event & Evidence Explorer`, `Deterministic Event Ledger`, `RING-0 LIVE`; ledger description.
2. Operations: `Verify Merkle`, `Export Evidence JSON`, primary `Pause Recording`.
3. KPI row:
   - `Events Ingested`, `14,892`, `+128/min`, session subtitle.
   - `WAL Storage Rate`, `4.8 KB/sec`, `Ring buffer 34% primed`.
   - `Intercepted Outliers`, `2`, `Airlock Held`, `Policy Gate 03 triggered`.
   - `Causal Verification`, `100%`, `Merkle Valid`, epoch timestamp.
4. Filter scrubber:
   - Channel options include `All Channels (Ring-0..Ring-3)`, selected `airlock.egress`, `wal.commit`, `synapse.ast`, `ipc.socket`, `enclave.sign`, `telemetry.sensor`.
   - Mission options include all plus `#108`, `#104`, `#115`, `#099` examples.
   - Outcome options: `Any Outcome`, `Quarantine Only`, `Pass Only`, `Indexed Only`, `Consensus Only`.
   - Actor field: `Worker / Actor regex...`.
   - Time range: selected `Last 15m`, `Last 1h`, `Since Boot (PID 4109)`; `RECORDER RUNNING`.
5. `Ring-0 Event Chronology`, `6 Visible`; column layout/wrap icon controls; columns `Timestamp`, `Channel`, `Actor / Engine`, `Payload Digest`, `Outcome`, `Mission`.
6. Rows show quarantine/pass/indexed/consensus/ingested outcomes across `airlock.egress`, `wal.commit`, `synapse.ast`, `ipc.socket`, `enclave.sign`, `telemetry.sensor`. Footer states `Buffer: 100,000 max ring capacity`, `Dropped frames: 0`, `Auto-scroll pinned to HEAD`.
7. Inspector: `#EVT-4109-082`, `QUARANTINE`, record timestamp/mission; `Causal Execution Chain`, `Policy Gate #03`, three numbered steps ending `Buffer quarantined. Zero bytes transmitted over NIC.`
8. `Raw Intercept Payload`, `application/json-ast`: destination, withheld secrets, token count, nonce, taint flag.
9. `Cryptographic Receipt`, `Enclave Signed`: Blake3 hash, `Signer: zero-root (Secure Enclave)`, `HW Attested`.
10. Inspector tabs/actions: selected `Airlock Intercept`, `Causal DAG`, `Mark Audited`; lower `Merkle Forest Partition`, epoch/leaf count, `Inspect Tree`.

**Interaction evidence:** `Pause Recording` toggles to yellow `Resume Recording` in local JavaScript. `Verify Merkle` temporarily shows `Verifying Blake3...` then `Merkle Tree OK`. The select/input controls have no filtering implementation; table rows and inspector tabs are presentation-only.

**Cockpit adaptation:** custom filter chips/selectors replace the export's browser `<select>` appearance. Runtime events/audit/invocations and Codex bridge events are separately identified. Selection drives a truthful inspector; bounded/truncated projections declare that state. Pause, export, verify, mark-audited, or tree actions are enabled only when the owning runtime has an exact operation.

**Acceptance checklist:**

- [ ] Header, four KPIs, filter scrubber, 7/5 list-inspector split, and selected-row linkage match the reference hierarchy.
- [ ] All visible selectors and range tabs use custom Zero styling, keyboard navigation, selected traits, and focus treatment.
- [ ] Event origin (`zerod` durable vs live Codex bridge) and historical/live state are explicit.
- [ ] Evidence payloads remain selectable and horizontally scrollable; secrets are redacted before presentation.
- [ ] Truncation, dropped history, offline state, and reconnecting state are visible rather than implied as live/complete.
- [ ] Pause/verify/export/audit actions do not use timer-based success simulation.

## Route: Airlock

**Asset ID:** `fa7ffe31fd43480eafbcc1f0b1cad4c2`

**PNG composition:** a narrow, tall safety workflow. Title/status and four KPIs lead to one dominant red-topped approval card. The card exposes provenance, sanitization, full payload, and three decision choices before the lower 8/4 history/policy split.

**HTML hierarchy and visible fixture copy:**

1. `Airlock: Local Boundary & Outbound Egress Gate`, `Strict Local Enclave (Fail-Closed)`, supporting boundary copy, `GATE-STATUS: ENFORCING`, `Sync State`.
2. KPI row:
   - Red `Pending Requests`, `1 Intercept`, explicit local-operator authorization.
   - `Quarantined Tokens`, `1,420 Tokens`, `2 Enclave Secrets withheld`.
   - `Active Egress Leases`, `0 Leases Active`, TTL/boundary-safe copy.
   - `Historical Audited`, `48 / 48`, WAL verification copy.
3. Red alert bar: `Outbound Egress Intercepted — Awaiting Local Operator Authorization`, `INTERCEPT_ID: z0-egr-9942`, `NONCE: 0x7f4c9a01`.
4. Provenance cards: `Mission #108 (AST Audit & Transpiler)`, `executor-alpha (PID: 4109 · sandboxed)`, target `https://api.anthropic.com/v1/messages`.
5. Yellow sanitization report: `Quarantined 1,420 tokens`, `ZERO_ROOT_KEY → Stripped 32 raw bytes (HMAC-SHA256)`, `WAL_SQLITE_SALT → Stripped 16 bytes`.
6. Payload panel: `payload_inspect_diff.json`, `Clean Sanity Pass`, size/signature, syntax-colored JSON including model, token limit, system/user messages, timestamp, nonce, redacted secret names, and `RULE-02-OPERATOR-SIGN`.
7. Decision note: `Approval grants an ephemeral single-flight SSL dispatch window of 15 seconds.` Controls: destructive `Deny & Purge Buffer`, neutral `Approve & Create Reusable Policy...`, primary `Approve Once & Send`.
8. `Historical Egress Ledger (Past 24h)`, `SQLite Ledger: 48 Events`; columns timestamp/domain/mission/bytes/policy/outcome; rows for Anthropic, PostHog, OpenAI, local terrarium, and GitHub with `Allowed`, `Blocked`, and `Quarantined`.
9. `Enclave Policies`, `New Boundary Rule`:
   - `RULE #1 Telemetry Blackhole`, `ACTIVE`, third-party analytics match, `DROP`.
   - `RULE #2 LLM Operator Signature`, `ACTIVE`, Anthropic/OpenAI match, `CHALLENGE`.
   - `RULE #3 Local IPC Whitelist`, `ACTIVE`, local/LAN match, `ALLOW_MUTUAL`.

**Interaction evidence:** no Airlock-specific JavaScript behavior exists. Buttons are visible control shells only; the PNG proves no decision result or dialog.

**Cockpit adaptation:** Project Zero approvals use exact daemon approval IDs; Codex approvals use the matching JSON-RPC request/response. The two authority domains stay visually labelled and mechanically separate. The reusable-policy control in the reference must be omitted or disabled until a reviewed, exact backend primitive exists; it cannot become an inferred “allow all.”

**Acceptance checklist:**

- [ ] Pending approval is the dominant page object and presents source, exact target, payload summary, deadline/lease terms, and identifier before controls.
- [ ] Project Zero and Codex approval cards have unmistakable source labels and never cross their response paths.
- [ ] Deny and approve controls name their exact effect; there is no broad allow-all action.
- [ ] Payload/evidence remains inspectable without exposing unredacted secret values.
- [ ] Historical ledger and policy cards show bounded snapshot data or labelled empty states; fixture policies are not invented.
- [ ] Destructive, pending, disabled, decided, expired, and transport-offline states are textually explicit and custom themed.

## Route: Zero Bot

**Asset ID:** `59e453ad8df940a78c8f92c1172107da`

**PNG composition:** the densest but shortest reference. Under the shell route strip sits a session breadcrumb and a 3/5/4 grid: project/thread explorer, live conversation/terminal, and current-run/diff inspector. All three columns align at the top and remain visually distinct white cards on a cream canvas.

**HTML hierarchy and visible fixture copy:**

1. Breadcrumb: `NODE 01`, `zero-core-kernel / AST Deserializer & IPC Wire Pipe`, `SANDBOX AIRLOCK ACTIVE`, `Blake3 Session Sig: 9c0a...f41e`; `Params`, `Share Session`.
2. Left explorer:
   - `Workspace Threads`, `9 Total`, `Filter threads & projects... ⌘F`, primary `New Agent Session`.
   - Expanded `zero-core-kernel` with three threads; selected `AST Deserializer & IPC Wire Pipe`, `running /bin/zsh`, `2m ago`, `qwen2.5-coder-32b-local`; `Cold SQLite Compaction Audit`; `Ring-0 Memory Leak Taint`.
   - Collapsed `terrarium-sensor-mesh` and `airlock-boundary-policies` project rows.
   - Local engine card: `deepseek-r1-distill-32b`, throughput/RAM meter, `Airgapped: Zero Cloud Egress`.
3. Center session bar: `AST Deserializer & Wire Pipe`, `Ring-0`, model, active tokens, deterministic-local copy; fork, export log, clear-context glyphs.
4. Operator message: avatar `OP`, `Operator`, timestamp, `LOCAL STDIN`, a request involving `ENOTCONN`, `/var/run/zerod.sock`, Rust retries, and local verification.
5. Expanded reasoning disclosure: `Analyzed local IPC socket descriptor (6 reasoning steps)` and three visible completed/synthesizing steps.
6. Agent message: `Z0`, `Zero Bot`, timestamp, `EXEC ENGAGED`; narrative about `enclave_transport.rs`, `lsof`, ring buffer, and retry backoff.
7. Terminal card: `exec: /bin/zsh (pid 4189) — ring0-sandbox`, `STDOUT STREAM`; command, compile/test output, warning, result; `Exit Code: 0 (SUCCESS)`, elapsed, `Re-run`, `Raw Stderr`.
8. Composer: multiline intent field; model control `Qwen 2.5 Coder 32B (Q4_K_M)`, attach glyph, `SANDBOX ON`, primary `Send Intent`.
9. Right inspector tabs: selected `Current Run`, `Code Diff`, `Telemetry`; pop-out glyph.
10. Task hero: `TASK #109 ACTIVE`, core allocation, `Enclave Socket Retry Patch`, source; four stats for elapsed, RSS, WAL, CPU.
11. `Execution Stages`: two completed steps, active `Run cargo test suite 78% (48s)` with progress, pending receipt step.
12. `Unified Code Diff`, `+14 / -4`, file path/language, one red deletion and four green additions.
13. Inspector actions: primary `Approve & Apply Patch`, `Rollback Diff`, `Flight Recorder →`.

**Interaction evidence:** the reasoning disclosure is the only Zero Bot behavior implemented by the HTML; it toggles the content and expand glyph. Project trees are visually expanded/collapsed but have no handler. Thread selection, new session, chat send, model control, terminal actions, inspector tabs, apply/rollback, and pop-out are presentation-only.

**Cockpit adaptation:** use the Project Zero-owned Codex app-server. The thread rail is real project/thread state; messages, plan items, tool/command output, diffs, approval cards, usage, interruptions, and unknown redacted protocol events are reducer output. `Connect Codex` is a visible manual action even though it is absent from the fixture. Assist/Work, model, effort, sandbox, approval policy, project, and thread selections use custom controls and are visible before sending. No view appearance may connect or start work.

**Acceptance checklist:**

- [ ] Wide layout preserves the 3/5/4 explorer/chat/inspector balance; compact layout stacks without losing selection context.
- [ ] Manual disconnected/connecting/connected/exited Codex state is always visible; rendering the route performs no connection, thread, turn, interruption, or approval action.
- [ ] Project/thread selection and Assist/Work/model/sandbox policy are custom controls with explicit selected/focus/disabled states.
- [ ] Streamed message deltas, reasoning/plan, tool calls, terminal output, diffs, token usage, approval requests, and unknown protocol events have distinct truthful cards.
- [ ] Terminal/diff content horizontally scrolls and remains selectable; histories are bounded with visible truncation metadata.
- [ ] Send is disabled until a project/thread/connected-session contract is satisfied and non-empty owner input is present.
- [ ] Apply/rollback/re-run/share/fork/pop-out controls are not enabled merely because the screenshot contains them.

## Supplied app icon

**Path:** `assets/stitch/project-zero-cockpit-interface/app-icon/project-zero-app-icon.png`

The source is a 1254×1254 opaque PNG (`hasAlpha: no`). It is not the orange Z0 wordmark used inside the screens.

Visible anatomy:

- Nearly black/navy square canvas with a large, inset rounded-square glass form.
- Cool blue edge glow, strongest along the upper-right and lower-left contours.
- Centered orbital system: a pale ice-blue luminous inner sphere, a broad near-black circular disk/ring around it, and a thin bright elliptical orbit crossing from lower-left to upper-right.
- A small black satellite sphere with a bright blue corona sits on the orbit near the upper-right.
- No text, letters, orange accent, transparency, or separate background layer is visible.

Icon acceptance:

- [ ] The exact supplied bitmap is the only image source used to generate `ProjectZero.icns`; no redraw, recolor, crop, or network fetch occurs.
- [ ] Generated representations remain square and preserve the rounded-square inset, orbital ellipse, satellite, dark margins, and blue bloom.
- [ ] Do not try to key out the dark background: the source is intentionally opaque.
- [ ] App bundle metadata points to the generated icon while the in-app Z0 mark remains a separate UI glyph.

## Page-agent implementation guardrails

- Build the native hierarchy and model projection, not the sample story. Screenshot fixture data can guide density and formatting only.
- Preserve the shared shell once; page files should supply route content, not recreate global bars, rails, frame chrome, or route navigation.
- Use semantic SwiftUI controls beneath custom presentation. Avoid visible stock macOS buttons, pickers, segmented controls, tabs, or text-field bezels.
- A control shown in HTML is not automatically an authorized feature. Enable it only when `CockpitModel` exposes an exact, reviewed action with truthful pending/success/failure state.
- Preserve safety meaning at compact widths: identifiers, authority source, target, lease/deadline, approval effect, transport state, and truncation must remain reachable.
- Use the PNG for final visual comparison and the HTML for copy/layout/state details. If they differ, the rendered PNG decides appearance and the HTML decides only facts not visible in the raster.
