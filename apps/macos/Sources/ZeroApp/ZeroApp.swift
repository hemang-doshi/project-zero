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

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        guard AppLifecyclePolicy.requestsMainWindowWhenReopened(hasVisibleWindows: flag) else { return true }
        if let window = sender.windows.first(where: { $0.canBecomeMain }) {
            window.makeKeyAndOrderFront(nil)
        } else {
            NotificationCenter.default.post(name: .zeroOpenCommandCenter, object: nil)
        }
        sender.activate(ignoringOtherApps: true)
        return true
    }
}

extension Notification.Name {
    static let zeroOpenCommandCenter = Notification.Name("dev.projectzero.open-command-center")
}

@main
struct ZeroApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = ZeroAppModel()

    var body: some Scene {
        Window("Project Zero", id: "command-center") {
            CommandCenterView(model: model)
                .task { model.start() }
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
                .task { model.start() }
        } label: {
            ZeroMenuBarLabel(model: model)
        }

        Settings {
            ZeroSettingsView(model: model)
        }
    }

}

private struct ZeroMenuBarLabel: View {
    @ObservedObject var model: ZeroAppModel
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        Label(
            MenuBarLabelPresentation.title(connected: model.connected, hasApprovals: !model.approvals.isEmpty),
            systemImage: model.connected ? "circle.dotted" : "bolt.slash"
        )
        .onReceive(NotificationCenter.default.publisher(for: .zeroOpenCommandCenter)) { _ in
            openWindow(id: "command-center")
            NSApp.activate(ignoringOtherApps: true)
        }
    }
}

private struct ZeroSettingsView: View {
    @ObservedObject var model: ZeroAppModel
    @AppStorage("appearance") private var appearance = "dark"

    var body: some View {
        Form {
            Section("Appearance") {
                Picker("Appearance", selection: $appearance) {
                    Text("Dark").tag("dark")
                    Text("Light").tag("light")
                    Text("System").tag("system")
                }
                .pickerStyle(.segmented)
            }

            Section("Models") {
                LabeledContent("Intent understanding") {
                    Text("GPT-5.6 Luna · Medium · fixed")
                        .foregroundStyle(.secondary)
                }
                modelPicker(
                    title: "Conversation",
                    selectedModel: Binding(get: { model.conversationModel }, set: { model.selectConversationModel($0) }),
                    reasoning: Binding(get: { model.conversationReasoning }, set: { model.selectConversationReasoning($0) })
                )
                modelPicker(
                    title: "Execution",
                    selectedModel: Binding(get: { model.executionModel }, set: { model.selectExecutionModel($0) }),
                    reasoning: Binding(get: { model.executionReasoning }, set: { model.selectExecutionReasoning($0) })
                )
                Text("Only models and reasoning levels advertised by the connected Codex account are selectable. Zero never substitutes a different model.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            Section("Codex") {
                LabeledContent("Authentication", value: model.snapshot?.codex.authentication.capitalized ?? "Offline")
                LabeledContent("Billing", value: "ChatGPT subscription · No API key")
                if let codexError = model.snapshot?.codex.error, !codexError.isEmpty {
                    Text(codexError).font(.caption).foregroundStyle(DesignTokens.red).textSelection(.enabled)
                }
            }

            Section("Local voice") {
                if let progress = model.voiceDownloadProgress {
                    ProgressView("Downloading Parakeet Unified locally…", value: progress)
                    Button("Cancel download") { model.cancelVoiceModelDownload() }
                } else if model.voiceModelsReady {
                    Label("Local voice model ready", systemImage: "checkmark.circle")
                } else {
                    Button("Download local voice model") { model.prepareVoiceModels() }
                    Text("Downloaded only after this explicit action. Audio remains in memory and only the final transcript is retained.")
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
        }
        .formStyle(.grouped)
        .padding(16)
        .frame(width: 540, height: 590)
    }

    @ViewBuilder
    private func modelPicker(
        title: String,
        selectedModel: Binding<String>,
        reasoning: Binding<String>
    ) -> some View {
        Picker(title + " model", selection: selectedModel) {
            ForEach(model.availableModels) { option in
                Text(option.displayName).tag(option.model)
            }
        }
        .disabled(model.availableModels.isEmpty)
        Picker(title + " reasoning", selection: reasoning) {
            ForEach(model.reasoningOptions(for: selectedModel.wrappedValue), id: \.self) { effort in
                Text(effort.capitalized).tag(effort)
            }
        }
        .disabled(model.reasoningOptions(for: selectedModel.wrappedValue).isEmpty)
    }
}

private struct CompactMenu: View {
    @ObservedObject var model: ZeroAppModel
    @Environment(\.openWindow) private var openWindow
    @Environment(\.openSettings) private var openSettings

    var body: some View {
        TimelineView(.periodic(from: Date(timeIntervalSinceReferenceDate: 0), by: 1)) { timeline in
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
