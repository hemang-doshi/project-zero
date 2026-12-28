# Project Zero UI UX Design Specification

**Version:** 0.2  
**Date:** 9 September 2026  
**Status:** Proposed design lock  
**Audience:** Project Zero owner and implementation contributors  
**Product authority:** The Project Zero Canonical Build Specification remains authoritative for runtime behavior, policy, security, protocol, and delivery semantics. This document defines the human interface that exposes those semantics.

## 1. Executive decision

Project Zero is a local-first personal runtime whose primary interface is a native macOS cockpit. It is not a chatbot, a generic dashboard, or a desktop replacement. Its visual language is **Zero Environment**: an instrument-like application that makes state, causality, authority, and uncertainty understandable without turning ordinary work into a visual performance.

The UI has two complementary modes:

- **Environment mode** explains the current system: focus, project, node health, attention, trust boundaries, and causal relationships.
- **Work Surface mode** supports precise work: projects, goals, agent activity, diffs, approval details, evidence, logs, and diagnostics.

Spatial presentation is allowed only when it reveals a real relationship, flow, ownership boundary, or history. Reading, editing, comparison, approval, and code inspection remain native, dense, and two-dimensional. The native app is complete without a spatial renderer.

### 1.1 Decisions locked by this specification

| Decision | Rationale | Rule |
|---|---|---|
| Native macOS cockpit is primary | Project selection, intent review, coding, approvals, and deep inspection need keyboard, accessibility, and platform-native behavior. | SwiftUI and AppKit own all consequential and text-heavy UI. |
| Menu bar is a companion | A compact companion is useful for focus and urgent state, but it cannot become a second cockpit. | No project picker, command composer, intent preview, coding stream, policy editor, or integration manager in the menu. |
| The Desktop display is a real node | It must report delivery truth, not merely a locally committed command. | The UI distinguishes committed locally, sent, acknowledged, rendered, queued, stale, and offline. |
| Environment and Work Surface coexist | The first supports orientation; the second supports execution. | Every environment object opens an equivalent native inspection route. |
| Spatial rendering is conditional | It is valuable for topology and causal history only if it remains reliable and accessible. | It is an isolated presentation experiment with a complete native 2D fallback. |
| Known commands stay deterministic | Routine focus and runtime controls must remain available without a model. | Model assistance is optional, bounded, reviewed, and visibly distinct from deterministic command parsing. |

### 1.2 Success in ten seconds

When the main window opens, the owner can answer these questions in under ten seconds:

1. What is the runtime doing now?
2. Which project and focus session are active?
3. Does anything require attention or approval?
4. Is the desk display online, stale, queued, or offline?
5. Is an executor acting, blocked, or waiting for input?
6. Did a meaningful action cross a trust boundary?

The interface must then provide a direct path to the evidence behind every answer.

## 2. Product model and design principles

### 2.1 Design principles

1. **Visual truth over theatre.** Animation, health color, progress, and links correspond to committed runtime state or explicitly labelled pending state. No random pulse represents work.
2. **Spatial for understanding and 2D for doing.** Depth, adjacency, and connection can explain systems. Tables, code, policies, task graphs, and logs stay legible in native work surfaces.
3. **Every consequential action is explainable.** The owner can inspect the actor, target, requested effect, policy outcome, scope, data class, grant, cost, and causal evidence.
4. **Offline is a designed state.** The UI preserves last-known state and freshness, and never disguises queued or uncertain delivery as success.
5. **Keyboard and assistive technology have parity.** No destination or action depends only on hover, depth, animation, or color.
6. **State before suggestion.** The cockpit opens on the current reality, not on an empty prompt or a feed of recommendations.
7. **Instrument grade restraint.** The interface is bespoke and memorable, but it is faster and clearer than a generic dashboard when serious work begins.

### 2.2 Non-goals

- A chat transcript as the product’s organizing metaphor.
- A literal room simulator, game navigation, virtual reality, or 3D editor.
- An anthropomorphic assistant, avatar, or decorative AI sparkle.
- A neon theme, unconstrained particles, or animated state that lacks a runtime fact.
- A network-dependent visual boot path, CDN-delivered assets, or a WebView that has authority over Zero.
- A feature set that becomes unavailable in reduced motion, VoiceOver, keyboard-only, low-power, or renderer-failure modes.

## 3. Information architecture

The long-lived information architecture has nine named spaces. Navigation and search show both the memorable name and conventional description. A space appears in the primary rail only when its underlying runtime primitive has useful data; otherwise it is available through search and an explanatory empty state rather than as a misleading unfinished screen.

| Space | Conventional description | Primary question | Initial release posture |
|---|---|---|---|
| The Desk | Home and current state | What is happening now? | First native surface |
| Mission Control | Goals | What durable outcome is in progress? | Feature-gated until goal data is available |
| Network | Nodes and connectivity | What is connected, stale, queued, or degraded? | First-class because desk delivery is current risk |
| Flight Recorder | Activity and causal history | What happened and why? | Native timeline first; spatial replay later |
| The Lab | Skills and evaluation | Why does a candidate exist and what changes if it is activated? | Feature-gated |
| Switchboard | Automations | What rule will fire, and what would it do? | Feature-gated |
| Airlock | Privacy and permissions | What leaves the owner-controlled boundary, with what authority? | First-class for approvals |
| Archive | Memory | What is retained, where did it come from, and can it be corrected or removed? | Feature-gated |
| Machine Room | Runtime diagnostics | Is Zero healthy and how do I recover it? | First-class but developer-disclosed |

### 3.1 Rail behavior

The Zero Rail is a compact native navigation rail, 56 to 64 points wide when collapsed. It keeps a stable order, exposes an icon and accessible label for every destination, and never relies on pointer dwell. A user preference can allow hover expansion, but explicit keyboard and click controls always exist.

The rail contains the active space, Needs Attention, search, settings, and an optional recent project or task section. Attention badges are sparse and semantic. A badge means a concrete pending approval, failure, needed input, or unreviewed meaningful event; it is not a count of background telemetry.

### 3.2 Global commands

| Command | Default shortcut | Behavior |
|---|---|---|
| Zero Bar | Option Space | Opens the structured command and intent surface. |
| Universal Search | Command K | Finds spaces, projects, tasks, nodes, evidence, commands, and settings. |
| Quick Inspector | Space when focus is not text input | Opens or pins the inspector for the selected entity. |
| Why | Command Shift W | Opens the causal chain for the selected explainable state. |
| Interrupt | Command Period | Interrupts the selected interruptible task or executor; ambiguity requires confirmation. |
| Primary spaces | Command 1 through Command 9 | Navigates by rail order when the target exists. |

Standard macOS shortcuts retain their expected meaning. All custom shortcuts are visible in menus, discoverable in search, and configurable where they conflict with an owner’s workflow.

## 4. Native application shell

The window uses a native title and toolbar, a left rail, a main content region, and a selection-driven inspector. The current destination, not the app name, is the window title. The toolbar has no more than three coherent groups: navigation and identity, compact current state, and the one most relevant action or attention indicator.

| Region | Owns | Must not become |
|---|---|---|
| Native title and toolbar | Current destination, current focus summary, attention entry point, contextually valid global action | A dense metrics strip or a second menu bar |
| Zero Rail | Stable spaces, search, attention, settings, recents | An always-expanded project tree |
| Primary region | The current environment or work surface | A permanent card grid |
| Context Inspector | Selection details, evidence, actions, history, policy context | A duplicate static dashboard |
| Transient lower region | Command affordance, status detail, or timeline when the selected space needs it | A permanent activity ticker |

The inspector is native and selection-driven. It is 320 to 420 points wide in wide layouts, can be pinned, collapses with a shortcut, and becomes a sheet or popover in compact widths. Entity type selects its tab set. A node inspector, for example, shows Overview, Delivery, Capabilities, and Activity; a task inspector shows Overview, Changes, and Evidence.

### 4.1 Adaptive layout

| Content width | Layout |
|---|---|
| 1400 points and wider | Rail, primary surface, and pinned inspector; full environment composition is permitted. |
| 1000 to 1399 points | Compact rail; inspector may overlay or narrow; secondary environment objects collapse. |
| 700 to 999 points | Rail becomes an explicit overlay; inspector becomes a sheet; Work Surface exposes two panels at a time. |
| Below 700 points or accessibility fallback | Native outline and list representation; no task, policy, or command capability is lost. |

## 5. The Desk and focus loop

### 5.1 Desk purpose

The Desk is the default surface. It presents a calm composition of the few facts that matter now, not a catalogue of all Zero data. It has at most five to seven competing objects or modules. Secondary facts are discoverable through the inspector, search, or their dedicated space.

The native D1 Desk is a composed 2D instrument view. It has the same semantic regions that a later spatial version may use, so the owner learns a stable model before any renderer experiment begins.

| Desk element | Glance content | Primary action | Evidence route |
|---|---|---|---|
| Zero Core | Runtime health, current focus elapsed time, attention count | Open runtime inspector | Machine Room and Why |
| Active Project | Name, repository state, active task or goal count | Open Work Surface | Project activity |
| Focus Instrument | RUNNING, PAUSED, or IDLE; elapsed time in H:MM:SS | Pause, resume, or end when valid | Session history |
| Desk Display node | Connection state, last freshness, queue count, latest delivery state | Open Delivery tab | Per-command trace |
| Executor module | Running, verifying, waiting, blocked, or idle; concise checkpoint | Open task | Task evidence |
| Attention queue | Pending approval, needed input, meaningful failure | Open exact item | Causal chain |

### 5.2 Focus and desk-display delivery

The current focus timer uses tabular numerals and always displays hours, minutes, and seconds once a session reaches an hour. It is not a count of accumulated minutes. State text accompanies every timer.

Pause and resume have separate truth layers:

| Stage | Meaning | UI treatment |
|---|---|---|
| Committed locally | The runtime transaction has completed. | Immediate state update with local timestamp. |
| Awaiting delivery | The node is online but no receipt is recorded yet. | Neutral or amber pending marker; never a false success check. |
| Delivered | The node has acknowledged the capability invocation. | Green delivery marker with receipt timestamp. |
| Rendered | The node reports the relevant visible state where that evidence exists. | Green rendered marker; this is the preferred success for display actions. |
| Queued | Delivery is eligible but the target is unavailable. | Amber queued state with expiry and last-known state. |
| Stale or uncertain | Freshness has lapsed or transport state cannot be proven. | Amber uncertainty state and recovery action. |
| Offline | The node is not currently connected. | Dimmed node, last seen time, no implied retry success. |

When the desk is connected, a focus control targets perceptually immediate local feedback and a sub-second confirmed display outcome. A long visible delay is shown as a delivery failure or recovery condition, not normalized as loading. The UI records local commit, transport send, receipt, and render timestamps whenever the protocol provides them.

### 5.3 Desk interaction

Single selection updates the inspector. Enter or a double click opens the related native work surface. Context menus expose valid direct actions; drag does not perform semantic state changes. A visual connection only appears for a real relationship in the render model. Selection can reveal secondary links without creating an unreadable topology graph.

## 6. Work Surface and Zero Bar

### 6.1 Canonical Work Surface

The Work Surface is the owner’s dense execution environment. It retains the familiar three-region model while using the same shell and inspector as every other space.

| Region | Contents | Rules |
|---|---|---|
| Left project tree | Projects, conversations or commands, goals and tasks, status, attention | Stable hierarchy, fast keyboard navigation, no spatial rendering. |
| Center work stream | Request, compiled interpretation, proposal, checkpoints, agent activity, verification, diffs, evidence, and steering | The most recent meaningful state is easy to find; verbose logs collapse by default. |
| Right inspector | Entity-specific overview, changes, activity, evidence, policy, and delivery | Tabs reflect entity schema and preserve selection while possible. |

Code diffs, logs, benchmark tables, policies, and file lists never become three-dimensional. A subtle environmental transition may communicate that a selected project opened into work, but it must finish quickly and be replaced by an immediate native surface when Reduce Motion is enabled.

### 6.2 Zero Bar

Zero Bar is a command compiler, not chat. A familiar natural-language entry field is permitted, but its outcome is always a typed, inspectable structure rather than an endless transcript.

1. **Input.** The owner writes a command or selects a known deterministic command.
2. **Compile.** The interface identifies project and path scope, goal or immediate action, executor, proposed capabilities, allowed and prohibited effects, deadline, budget, risk, and unresolved ambiguity.
3. **Clarify.** The UI asks only questions that materially change scope, authority, cost, data export, success criteria, or side effects.
4. **Preview.** The UI shows exact effects and any boundary crossing before execution.
5. **Create or execute.** A durable goal or direct invocation is created using the committed runtime path.
6. **Result.** The owner receives outcome, evidence, caveats, and direct links to the relevant task or history.

Known focus, project, and runtime commands resolve locally. Any model-assisted interpretation uses the approved routing policy, is visibly labelled, receives only approved context, and cannot silently obtain repository or shell authority. The Zero Bar must still work as a deterministic command surface when model assistance is unavailable.

## 7. Trust, approvals, and attention

### 7.1 Airlock

Airlock makes the local-to-external boundary inspectable. It is a native surface and native approval sheet, even when invoked from the environment. An export is represented as a specific payload crossing a named boundary, never as a generic “AI request.”

Every approval sheet contains:

- exact action and target;
- actor or executor and associated task or goal;
- fields considered, fields exported, and fields withheld;
- data classification and destination or provider;
- policy rule and grant scope or expiry;
- predicted cost where relevant;
- destructive or irreversible consequence; and
- clear Approve exact action and Deny choices.

Secret and prohibited content never enter the spatial render model. At most the renderer receives redacted presence metadata such as a count, an availability state, or a health signal.

### 7.2 Needs Attention

Needs Attention is a first-class queue, not a notification inbox. It contains only pending approvals, blocked work, required input, meaningful failures, and time-sensitive review. Each row answers what happened, why it matters, what action is required, and what happens if the owner does nothing. Notifications point into this queue and do not substitute for it.

## 8. Signature operational spaces

### 8.1 Network

Network visualizes actual nodes, capabilities, freshness, queues, and reconnect state. It is a topology surface, not a decorative network monitor. Node state is one of UNPAIRED, PAIRED, CONNECTING, ONLINE, SUSPECT, DEGRADED, OFFLINE, REVOKED, or RETIRED. Online, stale, and unknown are visibly different.

At glance, a node shows canonical name, class, lifecycle state, last freshness, major capability count, and queue count. Its inspector provides identity fingerprint, installed version, protocol profile, lease and heartbeat history, reconnects, capabilities, recent invocations, and recovery or revocation actions.

### 8.2 Flight Recorder

Flight Recorder is the evidence surface for event history, state projection, and causality. Its native timeline lets the owner scrub a historical timestamp. Historical mode is unmistakably labelled in both toolbar and content; no historical fact can masquerade as current state.

Why opens a causal chain that can include input, compiled intent, policy decision, goal or task, executor invocation, evidence, transport message, node receipt, state projection, and visible result. Each step links to the lowest appropriate raw evidence behind disclosure. High-rate telemetry is coalesced so playback explains events without replaying noise.

### 8.3 Mission Control, The Lab, Switchboard, and Archive

These surfaces are released only when their data primitive is durable and inspectable.

- **Mission Control** displays goal state, checkpoints, executor, budget, authority, allowed and prohibited actions, evidence, and pause, resume, or cancel. It does not imply that a model is working merely because a goal exists.
- **The Lab** displays the candidate lifecycle, evidence, benchmark baseline and comparison, privacy class, scope, activation target, and rollback target. Activation controls name the version and scope explicitly.
- **Switchboard** displays EVENT to CONDITION to POLICY to CAPABILITY. Its dry run shows matching conditions, policy result, effects, and data crossing, while guaranteeing no side effect.
- **Archive** presents retained content or summary, provenance, confidence, classification, retention, contradiction or supersession state, correction, and deletion. Search and editing are 2D.

### 8.4 Machine Room

Machine Room is intentionally technical but progressively disclosed. It includes daemon lifecycle, local API health, storage and WAL condition, projection lag, queue depth, reconnects, integration state, model cost, structured failures, backup age, and recovery tools. Its graphs use native drawing and bounded sampling. It is the evidence route for the status shown elsewhere, not a second source of truth.

## 9. Menu-bar companion

The menu bar answers a narrow question: “Is my current focus loop healthy, and is there an urgent action?” It is compact, fast, and safe to open repeatedly.

| Section | Content | Action |
|---|---|---|
| Runtime | Online, offline, or degraded with a concise freshness indicator | Open Zero |
| Focus | Project name, RUNNING or PAUSED, H:MM:SS timer | Pause or resume only when valid |
| Desk display | Online, queued, stale, or offline; latest delivery outcome | Open Network Delivery tab |
| Attention | Pending approval or required input count only | Open Needs Attention in the native app |
| Utility | Open Zero, Settings, Quit interface | Native app handles all detailed work |

The menu surface never owns project selection, typed intent, task steering, coding workflows, detailed approvals, integrations, automation editing, or settings with consequence. If the runtime is disconnected, it says so plainly and does not offer controls that cannot be committed. If a local command is committed but node delivery is pending, it shows the pending state rather than a success state.

## 10. Visual system

### 10.1 Character

Zero Environment is near-black, cool-neutral, and restrained. It draws from laboratory instruments, workstation software, high-end audio equipment, schematics, and modern macOS restraint. It is not a cyberpunk treatment. Borders, typography, and spacing carry more hierarchy than shadows, gradients, or glass.

### 10.2 Core tokens

| Token | Value | Use |
|---|---|---|
| zero.bg.0 | #06090D | Window and environment background |
| zero.bg.1 | #0A0F14 | Native panels |
| zero.bg.2 | #10171D | Elevated work surfaces |
| zero.bg.3 | #162027 | Selected or elevated controls |
| zero.line.1 | #233039 | Standard borders |
| zero.line.2 | #34434D | Strong boundaries |
| zero.text.primary | #EDF3F6 | Primary text |
| zero.text.secondary | #A7B4BC | Secondary text |
| zero.text.tertiary | #74828C | Metadata |
| zero.cyan | #78E7F6 | Selection and active computation |
| zero.green | #65E39A | Healthy, committed, delivered, passed |
| zero.amber | #F3C766 | Needs review, waiting, stale, queued, uncertain |
| zero.red | #FF6B72 | Denied, failed, destructive, interrupted |
| zero.blue | #79AFFF | Remote or informational path |
| zero.violet | #B99CFF | Optional model categorization only |

Color is never the only state carrier. Text, icon, shape, and freshness accompany it. Red is reserved for genuine failure, denial, interruption, or destructive consequence.

### 10.3 Typography and geometry

Use SF Pro or the system UI font for standard UI and SF Mono or the system monospaced design for identifiers, timing, code, traces, and compact instrumentation. Typical scale: 11 to 12 points metadata, 12 to 13 compact controls, 13 to 14 body, 15 to 17 section headings, and 20 to 28 rare state readouts. Large timers may use 28 to 40 point tabular numerals.

Use a 6, 10, 14, and 20 point radius scale. Most work surfaces use 8 to 12 point radii. Pills are restricted to compact state tokens, filters, and selectors. SF Symbols cover standard concepts; custom marks are reserved for Zero-specific concepts.

### 10.4 Zero Glyph

The Zero Glyph is a non-anthropomorphic computational presence. It can show current runtime attention, a causal path under inspection, or an actual action moving between named entities. It never roams randomly, does not replace the macOS pointer, and provides a Why route. In reduced motion it becomes a source and destination highlight rather than travel.

## 11. Motion and spatial semantics

Motion communicates state transition, selection, causal flow, signal flow, fresh data, time traversal, and direct manipulation feedback. Ambient motion is subtle, bounded, and stops or slows when the window is obscured, inactive, low power, or reduced motion is enabled.

| Timing class | Range | Use |
|---|---|---|
| Immediate | 70 to 130 ms | Press, hover, and keyboard feedback |
| UI transition | 140 to 240 ms | Inspector changes and compact controls |
| Structural | 220 to 380 ms | Panel movement and route changes |
| Spatial | 350 to 650 ms | Environment-to-work transition only |
| Narrative | 650 to 1200 ms | Explicit causal replay |
| Ambient | 4 to 20 seconds | Low-energy live field or signal only |

Signal grammar is semantic: solid line means current relation; dashed or dim line means stale, queued, inferred, or inactive; a broken line means disconnected; amber latch means review is required; green seal means a committed or verified result; red stop means blocked, denied, or interrupted. A cyan bloom may mark new committed state. Uncertainty always includes text or an icon.

Reduce Motion disables camera travel, cursor trails, parallax, and non-essential particles. It replaces motion with crossfades, outlines, and state labels. It preserves timeline scrub and all functional feedback.

## 12. Accessibility and input

The native shell is the authoritative accessibility tree. Every environment entity has a label, role, concise state or value, available actions, and stable focus order. The spatial renderer may expose a parallel semantic mirror only if its own accessibility is verified; it never becomes the sole path.

Required checks:

- Full Keyboard Access reaches every control and spatial destination.
- Focus indicators remain visible at high contrast.
- Color, depth, motion, and hover are never the sole means of conveying state.
- VoiceOver announces entity name, state, freshness, and available action without exposing secret data.
- Custom controls retain standard macOS roles, actions, and menu discoverability.
- Reduced Motion and increased contrast are tested as full product modes, not visual toggles.
- No sequence flashes more than three times per second.

## 13. Presentation architecture and trust boundary

### 13.1 Locked architecture

The app shell, command system, windows, native lists, inspectors, approvals, keyboard handling, accessibility, and all consequential controls use SwiftUI and AppKit. `zerod` remains the sole authority for committed runtime state. The app requests state and actions through the local authenticated API; it never reconstructs or silently modifies domain truth.

The presentation contract is a versioned, minimal render model. It includes only display-safe, committed summaries and optionally labelled optimistic UI state. It excludes credentials, private keys, access tokens, secret contents, unrestricted memory, raw sensitive documents, and any work-Mac data.

| Renderer input | Renderer output |
|---|---|
| Render revision, selected space, selection, runtime summary, context summaries, node states, goal and agent summaries, attention, relationships, historical view state, and preferences | Typed semantic UI events only: select entity, open entity, open inspector, navigate, seek timeline, request context menu, request Why |

The renderer cannot open the runtime socket, invoke capabilities, execute a shell command, load cloud APIs, or decide policy. Swift validates each semantic event and performs an ordinary native action or asks the runtime to perform an authorized operation.

### 13.2 Conditional spatial renderer

The spatial renderer is a D0 and D2 experiment, not a v0.2 launch dependency. It may use a locally bundled React Three Fiber and Three.js canvas in WebKit only after it passes the acceptance gates below. WebGPU is selected only after feature detection and successful initialization. WebGL is a tested fallback. Native 2D is the final fallback and contains every consequential feature.

The renderer loads only app-bundled assets from a local scheme. Its content policy blocks arbitrary network connections, remote fonts, analytics, CDN scripts, and remote textures. It uses an adaptive render scale, caps particle count and transparent overdraw, pauses or renders on demand when appropriate, and frees inactive scene resources.

| Gate | Pass condition | Failure behavior |
|---|---|---|
| Security | No direct runtime, network, credential, or secret access in static review and tests | Keep native 2D only |
| Functional parity | Keyboard, VoiceOver path, selection, inspector, navigation, and approvals work without the canvas | Do not release spatial path |
| Reliability | Renderer reload leaves the shell and running Zero work unaffected | Reload canvas or use native 2D |
| Performance | Direct selection is visible in one frame; Desk remains responsive on the target Mac and on battery | Lower quality, on-demand rendering, or native 2D |
| Power | Inactive or background scene does not sustain avoidable GPU work | Throttle or pause scene |

### 13.3 Technology decision matrix

| Concern | Decision | Boundary |
|---|---|---|
| Application shell and consequential controls | SwiftUI plus AppKit | Locked. Owns windows, toolbar, rail, inspector, commands, approvals, and accessibility. |
| Instrument graphs and 2D environment | Native SwiftUI drawing or Canvas | Default. Receives bounded summaries and never creates domain truth. |
| Local web host | WebKit only for the conditional spatial prototype | Web content loads from bundled local assets and must obey the render-model boundary. |
| Spatial scene | React Three Fiber and Three.js only after D3 gate | One Desk scene first. It is a presentation projection, not a second application. |
| GPU backend | WebGPU when available and initialized; tested WebGL fallback | Native 2D is the required final fallback. |
| Renderer animation | Native motion for native UI; web animation libraries only inside the isolated spatial experiment | No animation library controls policy, runtime state, or consequential UI. |
| Scene assets | Bundled and versioned local assets | No CDN, analytics, remote texture, or runtime asset fetch. |

## 14. Performance and measurement

The interface distinguishes perceived feedback from committed effect. Native selection, focus buttons, and inspector changes provide immediate feedback; a visual claim of completion requires the matching committed runtime or node evidence.

| Measure | Target | Measurement point |
|---|---|---|
| Local status read | p95 under 100 ms | Native app request to local response |
| Native control feedback | Under 100 ms perceived | Input to visible local state change |
| Inspector update | Under 150 ms for local state | Selection to populated native inspector |
| Connected display control | Sub-second visible result target | Local commit through node rendered receipt |
| Renderer selection | First visual response within one frame | Pointer or keyboard selection to outline or native inspector update |
| Environment animation | 60 fps target; higher only when available | Target Mac, wide and standard layouts |
| Inactive scene | No unnecessary continuous work | Occluded, background, and low-power observation |

Every delivery measurement stores correlation identifiers where the runtime makes them available. The UI summarizes latency but retains the detailed trace in Network or Flight Recorder. A stale connection, queued command, or missing receipt is an operational result, not a spinner.

## 15. D0 experiments and staged delivery

### D0 Design-language proof

Build mock-data prototypes for the native Desk, Work Surface, Airlock approval sheet, Network Delivery view, and Flight Recorder. The prototype proves the visual tokens, state grammar, command structure, and reduced-motion behavior. It does not need a 3D renderer to pass.

### D1 Native cockpit foundation

Implement the application window, toolbar, rail, inspector host, native Desk, focus loop, compact menu companion, search and Zero Bar host, accessibility tree, and a native 2D state outline. Replace the current menu-bar-first workflow rather than expanding it.

### D2 Delivery truth and evidence

Implement the delivery stages for the desk node, Network node inspector, timestamped command trace, offline and queue states, Why routing, and bounded Flight Recorder timeline. Acceptance includes reliable visible pause and resume evidence while connected and candid failure presentation while not connected.

### D3 Conditional spatial prototype

Implement the isolated render model bridge and one Desk scene only. Test WebGPU, WebGL, native fallback, reload, resize, keyboard navigation, VoiceOver mirror strategy, reduced motion, and battery impact. Do not add signature scenes until this gate passes.

### D4 Work and trust integration

Integrate the canonical Work Surface, structured Zero Bar preview, native approvals, and the project-to-work transition. Model-assisted interpretation remains disabled until the bounded context, structured output, cancellation, review, and tool-isolation contracts are proven.

### D5 Feature-gated signature spaces

Add Mission Control, The Lab, Switchboard, Archive, and enhanced Flight Recorder only as their durable runtime primitives become available. Remove mock-only visual behavior that cannot be driven by committed facts.

## 16. Acceptance criteria

The design is ready to lock when a working prototype demonstrates all of the following:

- The owner understands active project, focus state, active executor, desk display health, and attention in ten seconds.
- Menu focus control is compact, shows H:MM:SS, and never contains project selection or intent-entry workflow.
- A connected pause or resume is visibly acknowledged by the desk within the delivery target; otherwise the UI explicitly reports pending, queued, stale, uncertain, or offline.
- Every visible topology link and activity signal comes from supplied mock or committed render-model state.
- Every consequential action has a native, keyboard-accessible, inspectable route.
- Airlock review identifies exact action, target, data movement, policy, duration, and outcome before approval.
- The Work Surface handles dense task and evidence content without 3D decoration.
- Full Keyboard Access, VoiceOver, Increased Contrast, and Reduce Motion are verified end to end.
- The spatial canvas can fail, reload, or be disabled without losing any user capability or affecting `zerod`.
- Performance and power measurements meet the targets in Section 14 on the primary development Mac.

## 17. Research basis

This specification synthesized the Project Zero canonical build specification, the supplied v0.1 design draft and prototypes, the current runtime handoff, and the following primary external guidance.

- Apple Human Interface Guidelines, Toolbars: concise, deliberate groups and standard toolbar behavior. https://developer.apple.com/design/human-interface-guidelines/toolbars
- Apple Human Interface Guidelines, Keyboards: keyboard shortcuts and Full Keyboard Access. https://developer.apple.com/design/human-interface-guidelines/keyboards
- Apple WebKit documentation, WKWebView and WebKit for SwiftUI: native hosting of local web content and navigation policy. https://developer.apple.com/documentation/WebKit/WKWebView and https://developer.apple.com/documentation/webkit/webkit-for-swiftui
- Three.js official documentation and examples: WebGPU initialization, a WebGL backend path, and render-on-demand patterns. https://threejs.org/docs/ and https://threejs.org/manual/en/rendering-on-demand.html
- W3C WCAG 2.2, animation from interactions: non-essential motion must be disableable. https://www.w3.org/WAI/WCAG22/Understanding/animation-from-interactions.html

## 18. Definition of design success

The design succeeds when Project Zero feels like one coherent personal computational environment while remaining faster and clearer than a conventional app when serious work starts. The owner should first find it unmistakable, then immediately understand the system’s state and authority, and finally be able to use it for hours without cognitive friction. The machine is the interface; the evidence is the truth.
