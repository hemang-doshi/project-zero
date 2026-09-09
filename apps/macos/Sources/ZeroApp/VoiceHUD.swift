import AppKit
import SwiftUI

@MainActor
final class VoiceHUDController {
    private let panel: NSPanel

    init() {
        panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: 270, height: 64), styleMask: [.nonactivatingPanel, .hudWindow], backing: .buffered, defer: false)
        panel.level = .floating
        panel.isFloatingPanel = true
        panel.hidesOnDeactivate = false
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        panel.contentView = NSHostingView(rootView: HStack(spacing: 12) {
            Image(systemName: "waveform").foregroundStyle(DesignTokens.cyan)
            VStack(alignment: .leading, spacing: 2) {
                Text("Listening…").font(.headline)
                Text("Release ⌥Space to transcribe locally").font(.caption).foregroundStyle(.secondary)
            }
        }.padding(12).background(.ultraThinMaterial))
    }

    func show() {
        if let screen = NSScreen.main {
            panel.setFrameOrigin(NSPoint(x: screen.visibleFrame.midX - panel.frame.width / 2, y: screen.visibleFrame.minY + 42))
        }
        panel.orderFrontRegardless()
    }

    func hide() { panel.orderOut(nil) }
}
