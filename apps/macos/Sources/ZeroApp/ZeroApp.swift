import AppKit
import SwiftUI
import ZeroKit

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        AppLifecyclePolicy.terminatesWhenLastWindowClosed
    }
}

@main
struct ZeroApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = ZeroAppModel()
    @AppStorage("appearance") private var appearance = "dark"

    var body: some Scene {
        Window("Project Zero", id: "command-center") {
            CommandCenterView(model: model)
        }
        .defaultSize(width: 1180, height: 760)
        .windowResizability(.contentMinSize)
        .commands {
            CommandGroup(after: .newItem) {
                Button("New Conversation") { model.selectedSidebarID = "inbox" }
                    .keyboardShortcut("n")
            }
        }

        MenuBarExtra {
            CompactMenu(model: model)
        } label: {
            TimelineView(.periodic(from: .now, by: 1)) { timeline in
                Label(menuTitle(at: timeline.date), systemImage: model.connected ? "circle.dotted" : "bolt.slash")
            }
        }

        Settings {
            Form {
                Picker("Appearance", selection: $appearance) {
                    Text("Dark").tag("dark")
                    Text("Light").tag("light")
                    Text("System").tag("system")
                }
                .pickerStyle(.segmented)
                Text("Codex authentication and local voice models are managed by zerod. Project Zero never asks this app for an API key.")
                    .font(.caption).foregroundStyle(.secondary)
                if let progress = model.voiceDownloadProgress {
                    ProgressView("Downloading Parakeet Unified locally…", value: progress)
                    Button("Cancel download") { model.cancelVoiceModelDownload() }
                } else if model.voiceModelsReady {
                    Label("Local voice model ready", systemImage: "checkmark.circle")
                } else {
                    Button("Download local voice model") { model.prepareVoiceModels() }
                }
            }
            .padding(20)
            .frame(width: 430)
        }
    }

    private func menuTitle(at date: Date) -> String {
        guard model.connected else { return "Zero offline" }
        let elapsed = FocusDurationFormatter.string(milliseconds: model.elapsed(at: date))
        return "Zero \(elapsed)\(model.approvals.isEmpty ? "" : " •")"
    }
}

private struct CompactMenu: View {
    @ObservedObject var model: ZeroAppModel
    @Environment(\.openWindow) private var openWindow
    @Environment(\.openSettings) private var openSettings

    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { timeline in
            VStack(alignment: .leading, spacing: 8) {
            HStack {
                Circle().fill(model.focus?.state == "RUNNING" ? DesignTokens.green : DesignTokens.amber).frame(width: 7, height: 7)
                Text(model.focus?.project.isEmpty == false ? model.focus!.project : "No active focus").fontWeight(.semibold)
                Spacer()
                Text(model.focus?.state ?? "IDLE").font(.caption.monospaced())
            }
            LabeledContent("Elapsed", value: FocusDurationFormatter.string(milliseconds: model.elapsed(at: timeline.date)))
            LabeledContent("Desk display", value: model.deskState)
            if !model.approvals.isEmpty {
                Text("\(model.approvals.count) approval\(model.approvals.count == 1 ? "" : "s") need attention")
                    .font(.caption).foregroundStyle(DesignTokens.amber)
            }
            Divider()
            Button(model.focus?.state == "RUNNING" ? "Pause focus" : "Resume focus") { Task { await model.toggleFocus() } }
                .disabled(model.focus?.state == "IDLE" || model.busy)
            Button("Open Project Zero") {
                openWindow(id: "command-center")
                NSApp.activate(ignoringOtherApps: true)
            }
            Button("Settings…") { openSettings() }
            Divider()
            Button("Quit Project Zero") { NSApp.terminate(nil) }
            }
            .padding(10)
            .frame(width: 252)
        }
    }
}
