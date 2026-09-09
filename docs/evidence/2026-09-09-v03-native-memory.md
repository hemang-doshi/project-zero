# v0.3 native memory incident — 2026-09-09

Status: **P0 fixed in the development branch; production was not changed.**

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
menu-bar label. The label is now event-driven and contains only connection and
approval status. The elapsed timer remains inside the opened menu and main window,
using a stable reference-date schedule.

Post-fix evidence from signed 0.3.0-1 bundles and isolated sockets:

- 30-second guarded run: 107,072–121,296 KiB RSS.
- Extended guarded run: peak 121,360 KiB, then settled near 98,768 KiB.
- Fresh post-implementation 120-second guard: peak 144.6 MiB, below the
  256 MiB ceiling.
- CPU fell from the pre-fix 99.6% launch loop to idle-level sampling.
- The process never crossed the 256 MiB safety ceiling.

`tools/test-macos-memory.py` preserves the reproducible pre-install gate. The
release workflow runs it for 120 seconds with a 256 MiB ceiling. It does not load
FluidAudio models, contact production, or start a second daemon.
