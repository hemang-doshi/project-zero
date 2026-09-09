import AppKit
import SwiftUI
import ZeroKit

struct CommandCenterView: View {
    @ObservedObject var model: ZeroAppModel
    @AppStorage("appearance") private var appearance = "dark"

    var body: some View {
        HStack(spacing: 0) {
            ProjectSidebar(model: model)
                .frame(width: DesignTokens.sidebarWidth)
            Divider()
            VStack(spacing: 0) {
                FocusStrip(model: model)
                Divider()
                ConversationWorkspace(model: model)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            if model.inspectorVisible {
                Divider()
                TaskInspector(model: model)
                    .frame(width: DesignTokens.inspectorWidth)
            }
        }
        .background(DesignTokens.background)
        .frame(minWidth: 900, minHeight: 620)
        .preferredColorScheme(appearance == "light" ? .light : appearance == "system" ? nil : .dark)
        .toolbar {
            ToolbarItemGroup {
                Button { appearance = appearance == "dark" ? "light" : "dark" } label: {
                    Image(systemName: "circle.lefthalf.filled")
                }
                .accessibilityLabel("Toggle appearance")
                Button { model.inspectorVisible.toggle() } label: {
                    Image(systemName: "sidebar.right")
                }
                .accessibilityLabel("Toggle inspector")
            }
        }
        .task(id: model.selectedSidebarID) { await model.loadSelectedThread() }
    }
}

private struct ProjectSidebar: View {
    @ObservedObject var model: ZeroAppModel

    var groups: [SidebarGroup] {
        SidebarGrouper.groups(projects: model.projects, threads: model.threads, attentionCount: model.approvals.count + model.actionableSkills.count)
    }

    var body: some View {
        VStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 12) {
                Label("Zero", systemImage: "circle.dotted")
                    .font(.headline)
                Button { model.selectedSidebarID = "inbox" } label: {
                    HStack { Text("New conversation"); Spacer(); Text("⌘N").font(.caption.monospaced()) }
                }
                .buttonStyle(.bordered)
                .accessibilityLabel("New conversation")
            }
            .padding(12)
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 4) {
                    ForEach(groups) { group in
                        Text(group.title)
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(DesignTokens.textTertiary)
                            .padding(.top, 12)
                            .padding(.horizontal, 10)
                        ForEach(group.items) { item in
                            Button { model.selectedSidebarID = item.id } label: {
                                HStack(spacing: 9) {
                                    Image(systemName: icon(for: item.id)).frame(width: 16)
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(item.title).lineLimit(1)
                                        if let subtitle = item.subtitle {
                                            Text(subtitle).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                                        }
                                    }
                                    Spacer()
                                    if let badge = item.badge { Text("\(badge)").font(.caption2.monospacedDigit()).padding(.horizontal, 6).padding(.vertical, 2).background(.quaternary, in: Capsule()) }
                                }
                                .contentShape(Rectangle())
                                .padding(.horizontal, 9)
                                .padding(.vertical, 7)
                                .background(model.selectedSidebarID == item.id ? DesignTokens.surfaceRaised : .clear, in: RoundedRectangle(cornerRadius: 6))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                .padding(.horizontal, 6)
            }
            Spacer(minLength: 0)
            Divider()
            Button { NSApp.sendAction(Selector(("showSettingsWindow:")), to: nil, from: nil) } label: {
                Label("Settings", systemImage: "gearshape").frame(maxWidth: .infinity, alignment: .leading)
            }
            .buttonStyle(.plain)
            .padding(12)
        }
        .background(DesignTokens.sidebar)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Project navigation")
    }

    private func icon(for id: String) -> String {
        switch id {
        case "inbox": "tray"
        case "attention": "exclamationmark.circle"
        case "skills": "diamond"
        case "activity": "list.bullet.rectangle"
        default: "folder"
        }
    }
}

private struct FocusStrip: View {
    @ObservedObject var model: ZeroAppModel

    var body: some View {
        TimelineView(.periodic(from: Date(timeIntervalSinceReferenceDate: 0), by: 1)) { timeline in
            HStack(spacing: 10) {
                Circle().fill(model.focus?.state == "RUNNING" ? DesignTokens.green : DesignTokens.amber).frame(width: 7, height: 7)
                Text(model.focus?.project.isEmpty == false ? model.focus!.project : "No active focus").font(.callout.weight(.semibold)).lineLimit(1)
                Text(model.focus?.state ?? "IDLE").font(.caption2.monospaced()).foregroundStyle(model.focus?.state == "RUNNING" ? DesignTokens.green : DesignTokens.amber)
                Text(FocusDurationFormatter.string(milliseconds: model.elapsed(at: timeline.date))).font(.callout.monospacedDigit())
                Text("DESK \(model.deskState)").font(.caption2.monospaced()).foregroundStyle(model.deskState == "ONLINE" ? DesignTokens.green : DesignTokens.amber)
                Spacer()
                if let state = model.deliveryState {
                    Text(DeliveryPresentation.message(state: state, ageMilliseconds: Int64(timeline.date.timeIntervalSince(model.deliveryObservedAt) * 1_000)))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Button(model.focus?.state == "RUNNING" ? "Pause" : "Resume") { Task { await model.toggleFocus() } }
                    .buttonStyle(.bordered)
                    .disabled(model.focus?.state == "IDLE" || model.busy)
            }
            .padding(.horizontal, 14)
            .frame(height: DesignTokens.focusHeight)
            .background(DesignTokens.chrome)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Active focus session")
    }
}

private struct ConversationWorkspace: View {
    @ObservedObject var model: ZeroAppModel

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.headline)
                    Text("Project Zero · Luna understands, Sol executes")
                        .font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                Image(systemName: model.connected ? "checkmark.circle" : "bolt.slash")
                    .foregroundStyle(model.connected ? DesignTokens.green : DesignTokens.amber)
                    .accessibilityLabel(model.connected ? "Runtime connected" : "Runtime disconnected")
            }
            .padding(14)
            Divider()
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 18) {
                    if model.isDevelopmentProfile {
                        Label("Isolated development profile", systemImage: "hammer")
                            .font(.caption).foregroundStyle(DesignTokens.amber)
                    }
                    NarrativeCard(icon: "Z", label: "ZERO", text: "Project Zero is ready. Known commands stay local. Unknown conversation can route to Luna only after its isolation gate passes; coding proposals require your review before Sol starts.")
                    if let thread = model.selectedThread {
                        if model.threadDetail?.activities.isEmpty != false {
                            NarrativeCard(icon: "C", label: thread.readOnly ? "CODEX · READ-ONLY" : "CODEX", text: thread.preview.isEmpty ? (thread.name ?? "No activity yet") : thread.preview)
                        }
                        ForEach(Array((model.threadDetail?.activities ?? []).enumerated()), id: \.offset) { _, activity in
                            CodexActivityCard(activity: activity)
                        }
                    }
                    if !model.approvals.isEmpty {
                        NarrativeCard(icon: "!", label: "NEEDS ATTENTION", text: "\(model.approvals.count) action\(model.approvals.count == 1 ? "" : "s") waiting for an explicit decision.")
                    }
                    if model.selectedSidebarID == "skills" {
                        if model.skillSuggestions.isEmpty {
                            NarrativeCard(icon: "◇", label: "SKILLS", text: "No eligible skill evolution suggestions. Zero requires five evidence references across three owned tasks, including two explicit corrections.")
                        } else {
                            ForEach(model.skillSuggestions) { candidate in
                                SkillCandidateCard(candidate: candidate, model: model)
                            }
                        }
                    }
                    if !model.error.isEmpty {
                        Text(model.error).font(.caption).foregroundStyle(DesignTokens.red).textSelection(.enabled)
                    }
                    if !model.connected {
                        NarrativeCard(icon: "↻", label: "OFFLINE", text: "The command center is reconnecting. Typed work remains available; no command identity will be changed during uncertainty.")
                    }
                    if let proposal = model.pendingProposal {
                        CodingProposalCard(prompt: proposal, model: model)
                    }
                }
                .frame(maxWidth: 720, alignment: .leading)
                .padding(.horizontal, 36)
                .padding(.vertical, 24)
                .frame(maxWidth: .infinity, alignment: .center)
            }
            Spacer(minLength: 0)
            Composer(model: model)
        }
        .background(DesignTokens.background)
    }

    private var title: String {
        if let thread = model.selectedThread { return thread.name ?? "Codex task" }
        if let project = model.projects.first(where: { $0.id == model.selectedSidebarID }) { return project.name }
        switch model.selectedSidebarID {
        case "attention": return "Needs attention"
        case "skills": return "Skills"
        case "activity": return "Activity"
        default: return "Inbox"
        }
    }
}

private struct SkillCandidateCard: View {
    let candidate: SkillCandidateDTO
    @ObservedObject var model: ZeroAppModel
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("SKILL EVOLUTION · PROJECT SCOPE").font(.caption2.monospaced().weight(.semibold)).foregroundStyle(DesignTokens.cyan)
                    Text(candidate.skill).font(.title2.weight(.semibold))
                    Text("\(candidate.evidenceIDs.count) bounded references · \(candidate.projectID)").font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                Text(candidate.status.replacingOccurrences(of: "_", with: " ")).font(.caption2.monospaced().weight(.semibold)).padding(.horizontal, 8).padding(.vertical, 4).background(DesignTokens.surfaceRaised, in: Capsule())
            }
            HStack(spacing: 5) {
                SkillStep("EVIDENCE", active: true)
                SkillStep("RUN APPROVED", active: candidate.status != "SUGGESTED")
                SkillStep("BENCHMARKED", active: candidate.evaluation != nil)
                SkillStep("ACTIVATE", active: candidate.status == "ACTIVE" || candidate.status == "ROLLED_BACK")
            }
            if let evaluation = candidate.evaluation {
                HStack(spacing: 12) {
                    ScoreBox(label: "BASELINE", value: evaluation.baselineHoldout)
                    Image(systemName: "arrow.right").foregroundStyle(.secondary)
                    ScoreBox(label: "CANDIDATE", value: evaluation.candidateHoldout, accent: true)
                    Spacer()
                    Text("\(evaluation.criticalRegressions) critical regressions").font(.caption).foregroundStyle(evaluation.criticalRegressions == 0 ? DesignTokens.green : DesignTokens.red)
                }
            }
            Text("Nothing changes automatically. Generation, project activation, rollback, and global promotion are distinct authorized actions.").font(.caption).foregroundStyle(.secondary)
            HStack {
                if candidate.status == "SUGGESTED" { Button("Approve 12-turn run") { Task { await model.startEvolution(candidate) } }.buttonStyle(.borderedProminent) }
                if candidate.status == "READY" { Button("Activate for project") { Task { await model.activate(candidate) } }.buttonStyle(.borderedProminent) }
                if candidate.status == "ACTIVE" {
                    Button("Rollback") { Task { await model.rollback(candidate) } }
                    Button("Promote globally") { Task { await model.promoteGlobal(candidate) } }
                }
                if candidate.status == "RUNNING" { Button("Cancel run", role: .destructive) { Task { await model.cancelEvolution(candidate) } } }
                if candidate.status == "SUGGESTED" || candidate.status == "READY" { Button("Reject") { Task { await model.reject(candidate) } } }
            }
        }
        .padding(18)
        .background(DesignTokens.surface, in: RoundedRectangle(cornerRadius: DesignTokens.radius))
        .overlay(RoundedRectangle(cornerRadius: DesignTokens.radius).stroke(DesignTokens.line))
    }
}

private struct SkillStep: View {
    let label: String
    let active: Bool
    init(_ label: String, active: Bool) { self.label = label; self.active = active }
    var body: some View {
        Text(label).font(.caption2.monospaced().weight(.semibold)).foregroundStyle(active ? DesignTokens.green : DesignTokens.textTertiary).padding(.horizontal, 7).padding(.vertical, 4).background(active ? DesignTokens.green.opacity(0.12) : DesignTokens.surfaceRaised, in: RoundedRectangle(cornerRadius: 4))
    }
}

private struct ScoreBox: View {
    let label: String
    let value: Double
    var accent = false
    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(label).font(.caption2.monospaced()).foregroundStyle(.secondary)
            Text(value, format: .percent.precision(.fractionLength(0))).font(.title3.monospacedDigit().weight(.semibold)).foregroundStyle(accent ? DesignTokens.green : .primary)
        }
        .padding(10).background(DesignTokens.surfaceRaised, in: RoundedRectangle(cornerRadius: 6))
    }
}

private struct CodexActivityCard: View {
    let activity: CodexActivity
    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Text(activity.kind == "userMessage" ? "Y" : activity.kind == "agentMessage" ? "S" : "›")
                .font(.caption.bold()).foregroundStyle(DesignTokens.cyan)
                .frame(width: 22, height: 22).background(DesignTokens.surfaceRaised, in: Circle())
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(activity.title.uppercased()).font(.caption2.monospaced().weight(.semibold)).foregroundStyle(DesignTokens.textSecondary)
                    Spacer()
                    if let duration = activity.durationMS { Text(String(format: "%.1fs", Double(duration) / 1_000)).font(.caption2.monospacedDigit()).foregroundStyle(.secondary) }
                }
                if let detail = activity.detail, !detail.isEmpty {
                    Text(detail).font(activity.kind == "commandExecution" || activity.kind == "fileChange" ? .callout.monospaced() : .body).lineSpacing(3).textSelection(.enabled)
                }
            }
            .padding(10)
            .background(activity.kind == "userMessage" ? DesignTokens.surfaceRaised : .clear, in: RoundedRectangle(cornerRadius: DesignTokens.radius))
        }
    }
}

private struct CodingProposalCard: View {
    let prompt: String
    @ObservedObject var model: ZeroAppModel
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack { Text("CODING PROPOSAL").font(.caption2.monospaced().weight(.semibold)).foregroundStyle(DesignTokens.cyan); Spacer(); Text("Review before dispatch").font(.caption).foregroundStyle(.secondary) }
            Text(prompt).font(.callout).textSelection(.enabled)
            HStack {
                Text("GPT-5.6 SOL · MEDIUM · WORKSPACE WRITE").font(.caption2.monospaced()).foregroundStyle(.secondary)
                Spacer()
                Button("Dismiss") { model.dismissProposal() }
                Button("Continue task") { Task { await model.confirmProposal() } }.buttonStyle(.borderedProminent)
            }
        }
        .padding(14)
        .background(DesignTokens.surface, in: RoundedRectangle(cornerRadius: DesignTokens.radius))
        .overlay(RoundedRectangle(cornerRadius: DesignTokens.radius).stroke(DesignTokens.line))
    }
}

private struct NarrativeCard: View {
    let icon: String
    let label: String
    let text: String
    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Text(icon).font(.caption.bold()).foregroundStyle(DesignTokens.cyan).frame(width: 22, height: 22).background(DesignTokens.surfaceRaised, in: Circle())
            VStack(alignment: .leading, spacing: 7) {
                Text(label).font(.caption2.monospaced().weight(.semibold)).foregroundStyle(DesignTokens.textSecondary)
                Text(text).font(.body).foregroundStyle(.primary).lineSpacing(3)
            }
        }
    }
}

private struct Composer: View {
    @ObservedObject var model: ZeroAppModel
    var body: some View {
        VStack(spacing: 8) {
            TextField("Ask Zero or tell Codex what to do…", text: $model.composer, axis: .vertical)
                .textFieldStyle(.plain)
                .lineLimit(1...6)
                .accessibilityLabel("Ask Zero")
            HStack {
                Label(model.focus?.project ?? "Inbox", systemImage: "folder").font(.caption)
                Text("AUTO · Luna → Sol").font(.caption.monospaced()).foregroundStyle(DesignTokens.cyan)
                Spacer()
                Text("Hold ⌥Space to talk").font(.caption2).foregroundStyle(.secondary)
                Button { Task { await model.toggleVoiceButton() } } label: { Image(systemName: model.voiceCapturing ? "stop.fill" : "mic") }
                    .accessibilityLabel(model.voiceCapturing ? "Stop push to talk" : "Start push to talk")
                Button { Task { await model.sendComposer() } } label: { Image(systemName: model.pendingProposal == nil ? "arrow.up" : "checkmark") }
                    .disabled(model.composer.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || model.busy)
                    .accessibilityLabel("Send")
            }
        }
        .padding(12)
        .background(DesignTokens.surface, in: RoundedRectangle(cornerRadius: DesignTokens.radius))
        .overlay(RoundedRectangle(cornerRadius: DesignTokens.radius).stroke(DesignTokens.line))
        .padding(.horizontal, 36)
        .padding(.bottom, 16)
    }
}

private struct TaskInspector: View {
    @ObservedObject var model: ZeroAppModel
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack { Text("Inspector").font(.headline); Spacer(); Button { model.inspectorVisible = false } label: { Image(systemName: "xmark") }.buttonStyle(.plain).accessibilityLabel("Close inspector") }
                .padding(13)
            Divider()
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    InspectorSection(title: "EXECUTION") {
                        LabeledContent("State", value: model.selectedThread?.status.type.uppercased() ?? "LOCAL")
                        LabeledContent("Model", value: model.selectedThread?.model ?? "Deterministic / Luna → Sol")
                        LabeledContent("Reasoning", value: model.selectedThread?.reasoningEffort?.capitalized ?? "Medium")
                        LabeledContent("Project", value: model.projects.first(where: { $0.id == model.selectedProjectID })?.name ?? "Inbox")
                        LabeledContent("Authentication", value: model.snapshot?.codex.authentication.uppercased() ?? "UNAVAILABLE")
                        LabeledContent("API key", value: "No API key")
                    }
                    InspectorSection(title: "DELIVERY") {
                        LabeledContent("Desk", value: model.deskState)
                        LabeledContent("State", value: model.deliveryState?.uppercased() ?? "NONE")
                    }
                    if let thread = model.selectedThread, thread.status.type == "active", !thread.readOnly {
                        InspectorSection(title: "CONTROL") {
                            Button("Interrupt task", role: .destructive) { Task { await model.interruptSelectedTask() } }
                        }
                    }
                    InspectorSection(title: "APPROVALS") {
                        if model.approvals.isEmpty { Text("Nothing waiting").foregroundStyle(.secondary) }
                        ForEach(model.approvals) { approval in
                            VStack(alignment: .leading, spacing: 6) {
                                Text(approval.capability ?? approval.method ?? "Codex approval").font(.callout.weight(.semibold))
                                Text(approval.node ?? approval.summary ?? "Review required").font(.caption).foregroundStyle(.secondary)
                                HStack {
                                    Button("Approve") { Task { await model.respond(to: approval, approve: true) } }
                                    Button("Deny") { Task { await model.respond(to: approval, approve: false) } }
                                }
                            }
                        }
                    }
                    InspectorSection(title: "SKILL EVOLUTION") {
                        if model.skillSuggestions.isEmpty { Text("No eligible suggestions").foregroundStyle(.secondary) }
                        ForEach(model.skillSuggestions) { candidate in
                            VStack(alignment: .leading, spacing: 6) {
                                Text(candidate.skill).font(.callout.weight(.semibold))
                                Text("\(candidate.status) · \(candidate.evidenceIDs.count) evidence refs").font(.caption).foregroundStyle(.secondary)
                                HStack {
                                    if candidate.status == "SUGGESTED" {
                                        Button("Approve run") { Task { await model.startEvolution(candidate) } }
                                        Button("Reject") { Task { await model.reject(candidate) } }
                                    } else if candidate.status == "READY" {
                                        Button("Activate") { Task { await model.activate(candidate) } }
                                        Button("Reject") { Task { await model.reject(candidate) } }
                                    } else if candidate.status == "ACTIVE" {
                                        Button("Rollback") { Task { await model.rollback(candidate) } }
                                        Button("Promote globally") { Task { await model.promoteGlobal(candidate) } }
                                    } else if candidate.status == "RUNNING" {
                                        Button("Cancel run") { Task { await model.cancelEvolution(candidate) } }
                                    }
                                }
                            }
                        }
                    }
                    if model.error.contains("not confirmed") { Button("Retry pending action") { Task { await model.retryPending() } } }
                }
                .padding(13)
            }
        }
        .background(DesignTokens.sidebar)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Task inspector")
    }
}

private struct InspectorSection<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content
    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Text(title).font(.caption2.monospaced().weight(.semibold)).foregroundStyle(DesignTokens.textTertiary)
            content
        }
    }
}
