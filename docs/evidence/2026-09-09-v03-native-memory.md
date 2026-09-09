# v0.3 native memory incident — 2026-09-09

Status: **P0 fixed and the guarded signed build is installed.**

The pre-release `ZeroApp` caused macOS to display an application-memory alert.
The isolated v0.3 app and daemon were stopped immediately. The installed v0.2
menu and daemon remained at approximately 44 MiB and 30 MiB RSS respectively.
No Project Zero voice-model directory existed, so this was not local-model
storage or an ASR model load.

An isolated reproduction reached 1,069,264 KiB RSS in roughly twelve seconds and
was terminated by a 1 GiB guard. `vmmap` measured a 937.1 MiB physical footprint,
including about 919.5 MiB resident `MALLOC_SMALL` allocations and roughly nine
million allocations. A three-second sample found the main thread continuously
inside SwiftUI `MenuBarExtraController.updateButton`, regenerating the status-bar
symbol while `MenuBarExtra` was still finishing launch.

The trigger was the second-by-second `TimelineView` embedded directly in the
menu-bar label. The label and opened compact menu are now event-driven. The main
window timer uses a stable reference-date schedule.

Two later `ZeroApp` crash reports were inspected separately and were not OOMs.
One was a Swift 6 actor-isolation trap when Core Audio invoked a MainActor-bound
tap callback from its realtime queue; the other was SwiftUI menu-host recursion
while live timer content changed menu items. Realtime audio conversion/append
state now lives outside MainActor, and the compact menu has no live
`TimelineView`.

Post-fix evidence from signed 0.3.0-1 bundles and isolated sockets:

- 30-second guarded run: 107,072–121,296 KiB RSS.
- Extended guarded run: peak 121,360 KiB, then settled near 98,768 KiB.
- Fresh final 120-second guard: peak 140.8 MiB, below the 256 MiB ceiling.
- Installed full quit/relaunch: 121.8 MiB RSS after three seconds; historical
  crash-report count remained two.
- Live 12-second push-to-talk after loading the local model: approximately
  140.3 MiB RSS, no crash and no audio files retained.
- CPU fell from the pre-fix 99.6% launch loop to idle-level sampling.
- The process never crossed the 256 MiB safety ceiling.

`tools/test-macos-memory.py` preserves the reproducible pre-install gate. The
release workflow runs it for 120 seconds with a 256 MiB ceiling. It does not load
FluidAudio models, contact production, or start a second daemon. The 595 MiB
on-disk voice model is storage, not process memory; it is checked cheaply at
launch and loaded only on first push-to-talk.
