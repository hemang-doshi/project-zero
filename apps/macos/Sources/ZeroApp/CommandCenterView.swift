import AppKit
import SwiftUI
import ZeroKit

struct CommandCenterView: View {
    @ObservedObject var model: ZeroAppModel
    @AppStorage("appearance") private var appearance = "dark"

    var body: some View {
        NavigationSplitView {
            ProjectSidebar(model: model)
                .navigationSplitViewColumnWidth(min: 200, ideal: DesignTokens.sidebarWidth, max: 340)
        } detail: {
            VStack(spacing: 0) {
                FocusStrip(model: model)
                Divider()
                ConversationWorkspace(model: model)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .inspector(isPresented: $model.inspectorVisible) {
                TaskInspector(model: model)
                    .inspectorColumnWidth(min: 260, ideal: DesignTokens.inspectorWidth, max: 420)
            }
        }
        .navigationSplitViewStyle(.balanced)
        .background(DesignTokens.background)
        .frame(minWidth: 680, minHeight: 560)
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
    @Environment(\.openSettings) private var openSettings
    @State private var inboxExpanded = true
    @State private var collapsedProjects: Set<String> = []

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
                    sectionLabel("PERSONAL")
                    DisclosureGroup(isExpanded: $inboxExpanded) {
						ForEach(CodexWorkspaceGrouper.ungrouped(threads: model.threads)) { thread in
                            threadButton(thread, indentation: 17)
                        }
                    } label: {
                        sidebarButton(id: "inbox", title: "Inbox", subtitle: "General conversation", icon: "tray")
                    }
                    .padding(.trailing, 9)
                    sidebarButton(
                        id: "attention", title: "Needs attention", subtitle: nil, icon: "exclamationmark.circle",
                        badge: model.approvals.count + model.actionableSkills.count
                    )

                    sectionLabel("PROJECTS")
                    ForEach(model.projects.filter { !$0.removed }.sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }) { project in
                        DisclosureGroup(isExpanded: projectExpansion(project.id)) {
                            let projectThreads = sortedThreads(model.threads.filter { $0.projectID == project.id })
                            if projectThreads.isEmpty {
                                Text("No Codex tasks")
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                                    .padding(.leading, 35)
                                    .padding(.vertical, 5)
                            } else {
                                ForEach(projectThreads) { thread in threadButton(thread, indentation: 17) }
                            }
                        } label: {
                            Button { model.selectedSidebarID = project.id } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: "folder").frame(width: 16)
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(project.name).lineLimit(1)
                                        Text("\(model.threads.filter { $0.projectID == project.id }.count) Codex tasks")
                                            .font(.caption2).foregroundStyle(.secondary)
                                    }
                                    Spacer()
                                }
                                .contentShape(Rectangle())
                                .padding(.vertical, 5)
                                .background(model.selectedSidebarID == project.id ? DesignTokens.surfaceRaised : .clear, in: RoundedRectangle(cornerRadius: 6))
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.horizontal, 9)
                    }
					ForEach(CodexWorkspaceGrouper.groups(threads: model.threads)) { workspace in
						DisclosureGroup(isExpanded: projectExpansion("codex:\(workspace.path)")) {
							ForEach(workspace.threads) { thread in threadButton(thread, indentation: 17) }
						} label: {
							HStack(spacing: 8) {
								Image(systemName: "folder").frame(width: 16)
								VStack(alignment: .leading, spacing: 2) {
									Text(workspace.name).lineLimit(1)
									Text("\(workspace.threads.count) Codex tasks").font(.caption2).foregroundStyle(.secondary)
								}
								Spacer()
							}
							.padding(.vertical, 5)
						}
						.padding(.horizontal, 9)
					}

                    sectionLabel("LIBRARY")
                    sidebarButton(id: "skills", title: "Skills", subtitle: "Evidence-led improvements", icon: "diamond")
                    sidebarButton(id: "activity", title: "Activity", subtitle: nil, icon: "list.bullet.rectangle")
                }
                .padding(.horizontal, 6)
            }
            Spacer(minLength: 0)
            Divider()
            Button { openSettings() } label: {
                Label("Settings", systemImage: "gearshape").frame(maxWidth: .infinity, alignment: .leading)
            }
            .buttonStyle(.plain)
            .padding(12)
        }
        .background(DesignTokens.sidebar)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Project navigation")
    }

    private func sectionLabel(_ title: String) -> some View {
        Text(title)
            .font(.caption2.weight(.semibold))
            .foregroundStyle(DesignTokens.textTertiary)
            .padding(.top, 12)
            .padding(.horizontal, 10)
    }

    private func sortedThreads(_ threads: [CodexThreadSummary]) -> [CodexThreadSummary] {
        threads.sorted { $0.updatedAt > $1.updatedAt }
    }

    private func projectExpansion(_ projectID: String) -> Binding<Bool> {
        Binding(
            get: { !collapsedProjects.contains(projectID) },
            set: { expanded in
                if expanded { collapsedProjects.remove(projectID) }
                else { collapsedProjects.insert(projectID) }
            }
        )
    }

    private func threadButton(_ thread: CodexThreadSummary, indentation: CGFloat) -> some View {
        sidebarButton(
            id: "thread:\(thread.id)",
            title: thread.name ?? (thread.preview.isEmpty ? "Untitled task" : thread.preview),
            subtitle: thread.readOnly ? "Read-only · \(thread.status.displayName)" : thread.status.displayName,
            icon: thread.status.type == "active" ? "circle.fill" : "number",
            indentation: indentation
        )
    }

    private func sidebarButton(
        id: String,
        title: String,
        subtitle: String?,
        icon: String,
        badge: Int = 0,
        indentation: CGFloat = 0
    ) -> some View {
        Button { model.selectedSidebarID = id } label: {
            HStack(spacing: 9) {
                Image(systemName: icon).frame(width: 16)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).lineLimit(1)
                    if let subtitle {
                        Text(subtitle).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                    }
                }
                Spacer()
                if badge > 0 {
                    Text("\(badge)").font(.caption2.monospacedDigit()).padding(.horizontal, 6).padding(.vertical, 2).background(.quaternary, in: Capsule())
                }
            }
            .contentShape(Rectangle())
            .padding(.leading, 9 + indentation)
            .padding(.trailing, 9)
            .padding(.vertical, 7)
            .background(model.selectedSidebarID == id ? DesignTokens.surfaceRaised : .clear, in: RoundedRectangle(cornerRadius: 6))
        }
        .buttonStyle(.plain)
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
                Text("\(model.displayName(for: model.executionModel).uppercased()) · \(model.executionReasoning.uppercased()) · WORKSPACE WRITE")
                    .font(.caption2.monospaced()).foregroundStyle(.secondary)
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
                Text("AUTO · Luna intent → \(model.displayName(for: model.executionModel))")
                    .font(.caption.monospaced()).foregroundStyle(DesignTokens.cyan).lineLimit(1)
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
    @State private var taskTab = "Overview"
    @State private var skillTab = "Evidence"

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack { Text(inspectorTitle).font(.headline); Spacer(); Button { model.inspectorVisible = false } label: { Image(systemName: "xmark") }.buttonStyle(.plain).accessibilityLabel("Close inspector") }
                .padding(13)
            Divider()
            if model.inspectorContext == .task {
                Picker("Task details", selection: $taskTab) {
                    ForEach(["Overview", "Changes", "Activity"], id: \.self, content: Text.init)
                }
                .pickerStyle(.segmented)
                .padding(10)
            } else if model.inspectorContext == .skills {
                Picker("Skill details", selection: $skillTab) {
                    ForEach(["Evidence", "Benchmark", "Lineage"], id: \.self, content: Text.init)
                }
                .pickerStyle(.segmented)
                .padding(10)
            }
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    inspectorContent
                    if model.error.contains("not confirmed") { Button("Retry pending action") { Task { await model.retryPending() } } }
                }
                .padding(13)
            }
        }
        .background(DesignTokens.sidebar)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Task inspector")
    }

    private var inspectorTitle: String {
        switch model.inspectorContext {
        case .task: "Task inspector"
        case .project: "Project inspector"
        case .inbox: "Inbox inspector"
        case .attention: "Attention inspector"
        case .skills: "Candidate inspector"
        case .activity: "Activity inspector"
        }
    }

    @ViewBuilder private var inspectorContent: some View {
        switch model.inspectorContext {
        case .task: taskContent
        case .project: projectContent
        case .inbox: inboxContent
        case .attention: approvalsContent
        case .skills: skillContent
        case .activity: deliveryContent
        }
    }

    @ViewBuilder private var taskContent: some View {
        if taskTab == "Changes" {
            InspectorSection(title: "CHANGED FILES") {
                let changes = (model.threadDetail?.activities ?? []).filter { $0.kind == "fileChange" }
                if changes.isEmpty { Text("No file changes reported").foregroundStyle(.secondary) }
                ForEach(Array(changes.enumerated()), id: \.offset) { _, change in
                    VStack(alignment: .leading, spacing: 3) {
                        Text(change.title).font(.callout.weight(.semibold))
                        Text(change.detail ?? "Change details unavailable").font(.caption.monospaced()).textSelection(.enabled)
                    }
                }
            }
        } else if taskTab == "Activity" {
            InspectorSection(title: "LIVE TASK ACTIVITY") {
                let activities = model.threadDetail?.activities ?? []
                if activities.isEmpty { Text("No task activity reported").foregroundStyle(.secondary) }
                ForEach(Array(activities.enumerated()), id: \.offset) { _, activity in
                    VStack(alignment: .leading, spacing: 3) {
                        Text(activity.title).font(.callout.weight(.semibold))
                        if let detail = activity.detail { Text(detail).font(.caption).lineLimit(4).textSelection(.enabled) }
                    }
                }
            }
            taskControl
        } else {
            InspectorSection(title: "EXECUTION") {
                LabeledContent("State", value: model.selectedThread?.status.displayName.uppercased() ?? "UNKNOWN")
                LabeledContent("Model", value: model.selectedThread?.model ?? model.executionModel)
                LabeledContent("Reasoning", value: model.selectedThread?.reasoningEffort?.capitalized ?? model.executionReasoning.capitalized)
				LabeledContent("Project", value: model.selectedProject?.name ?? model.selectedThread.map { URL(fileURLWithPath: $0.cwd).lastPathComponent } ?? "Inbox")
                LabeledContent("Access", value: model.selectedThread?.readOnly == true ? "Read-only" : "Zero owned")
                LabeledContent("Sandbox", value: "Workspace write · no network")
            }
            deliveryContent
            accountContent
            taskControl
        }
    }

    @ViewBuilder private var taskControl: some View {
        if let thread = model.selectedThread, thread.status.type == "active", !thread.readOnly {
            InspectorSection(title: "CONTROL") {
                Button("Interrupt task", role: .destructive) { Task { await model.interruptSelectedTask() } }
            }
        }
    }

    @ViewBuilder private var projectContent: some View {
        InspectorSection(title: "PROJECT") {
            LabeledContent("Name", value: model.selectedProject?.name ?? "Unknown")
            LabeledContent("Path", value: model.selectedProject?.path ?? "Unavailable")
            LabeledContent("Codex tasks", value: "\(model.threads.filter { $0.projectID == model.selectedProjectID }.count)")
            LabeledContent("Focus", value: model.focus?.projectID == model.selectedProjectID ? (model.focus?.state ?? "IDLE") : "Not active")
        }
        InspectorSection(title: "RECENT TASKS") {
            let threads = model.threads.filter { $0.projectID == model.selectedProjectID }.sorted { $0.updatedAt > $1.updatedAt }
            if threads.isEmpty { Text("No Codex tasks").foregroundStyle(.secondary) }
            ForEach(threads.prefix(10)) { thread in
                Button(thread.name ?? thread.preview) { model.selectedSidebarID = "thread:\(thread.id)" }
                    .buttonStyle(.plain)
            }
        }
        accountContent
    }

    @ViewBuilder private var inboxContent: some View {
        InspectorSection(title: "ROUTING") {
            LabeledContent("Intent", value: "GPT-5.6 Luna · Medium · fixed")
            LabeledContent("Conversation", value: "\(model.displayName(for: model.conversationModel)) · \(model.conversationReasoning.capitalized)")
            LabeledContent("Execution", value: "\(model.displayName(for: model.executionModel)) · \(model.executionReasoning.capitalized)")
        }
        InspectorSection(title: "INBOX") {
            LabeledContent("Unmatched tasks", value: "\(model.threads.filter(\.inbox).count)")
            Text("Tasks whose working directory does not exactly match a registered project remain here.")
                .font(.caption).foregroundStyle(.secondary)
        }
        accountContent
    }

    @ViewBuilder private var approvalsContent: some View {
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
        InspectorSection(title: "SKILL SUGGESTIONS") {
            LabeledContent("Actionable", value: "\(model.actionableSkills.count)")
        }
    }

    @ViewBuilder private var skillContent: some View {
        if skillTab == "Benchmark" {
            InspectorSection(title: "HELD-OUT RESULTS") {
                ForEach(model.skillSuggestions) { candidate in
                    Text(candidate.skill).font(.callout.weight(.semibold))
                    if let evaluation = candidate.evaluation {
                        LabeledContent("Baseline", value: evaluation.baselineHoldout.formatted(.percent.precision(.fractionLength(0))))
                        LabeledContent("Candidate", value: evaluation.candidateHoldout.formatted(.percent.precision(.fractionLength(0))))
                        LabeledContent("Critical regressions", value: "\(evaluation.criticalRegressions)")
                    } else {
                        Text("Not benchmarked").foregroundStyle(.secondary)
                    }
                }
            }
        } else if skillTab == "Lineage" {
            InspectorSection(title: "LINEAGE") {
                ForEach(model.skillSuggestions) { candidate in
                    Text(candidate.skill).font(.callout.weight(.semibold))
                    LabeledContent("Baseline", value: candidate.baselineDigest)
                    LabeledContent("Candidate", value: candidate.candidateDigest ?? "Not generated")
                    LabeledContent("Scope", value: candidate.globallyPromoted == true ? "All Zero projects" : candidate.projectID)
                }
            }
        } else {
            InspectorSection(title: "EVIDENCE") {
                if model.skillSuggestions.isEmpty { Text("No eligible suggestions").foregroundStyle(.secondary) }
                ForEach(model.skillSuggestions) { candidate in
                    Text(candidate.skill).font(.callout.weight(.semibold))
                    LabeledContent("References", value: "\(candidate.evidenceIDs.count)")
                    LabeledContent("State", value: candidate.status)
                    Text("Local Zero-owned task evidence only. No audio or unrelated Codex tasks.")
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder private var deliveryContent: some View {
        InspectorSection(title: "DISPLAY DELIVERY") {
            LabeledContent("Desk", value: model.deskState)
            LabeledContent("State", value: model.deliveryState?.uppercased() ?? "NONE")
            if let trace = model.latestDelivery {
                LabeledContent("Attempt", value: "\(trace.attempt)")
                if let duration = trace.renderDurationMS { LabeledContent("Render", value: "\(duration) ms") }
                if let revision = trace.revision { LabeledContent("Revision", value: "\(revision)") }
            }
        }
    }

    @ViewBuilder private var accountContent: some View {
        InspectorSection(title: "ACCOUNT") {
            LabeledContent("Login", value: model.snapshot?.codex.authentication.capitalized ?? "Unavailable")
            LabeledContent("Models", value: "\(model.availableModels.count) available")
            LabeledContent("Billing", value: "No API key")
        }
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
