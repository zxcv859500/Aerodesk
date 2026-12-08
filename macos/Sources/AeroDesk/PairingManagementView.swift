import AeroDeskCore
import AppKit
import SwiftUI

@MainActor
struct PairingManagementView: View {
    @ObservedObject var model: PairingManager
    let relayAddress: String
    let hostKey: String
    var isHostBusy = false
    var onSessionApproved: ((DirectorySessionApprovalChallenge, String) async -> Void)? = nil
    var onSessionResumed: ((DirectoryActiveHostSession) async -> Void)? = nil

    @State private var pairingCode = ""
    @State private var displayName = "내 PC"

    private var hasRelayAddress: Bool { !relayAddress.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                hostSection
                pairHostSection
                savedHostsSection
                if let error = model.errorMessage {
                    Label(error, systemImage: "exclamationmark.triangle")
                        .font(.callout)
                        .foregroundStyle(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(24)
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .background(Color(nsColor: .windowBackgroundColor))
        .onAppear { model.loadSavedHosts() }
    }

    private var hostSection: some View {
        GroupBox("이 Mac에 연결 요청") {
            VStack(alignment: .leading, spacing: 12) {
                Text("짧은 시간 동안 유효한 코드를 만든 뒤, 다른 AeroDesk 기기에서 입력하세요.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                if let presence = model.hostPresence {
                    Label("이 Mac: \(presence == "online" ? "온라인" : "오프라인")", systemImage: "circle.fill")
                        .font(.caption)
                        .foregroundStyle(presence == "online" ? Color.green : Color.gray)
                }
                if let error = model.hostPresenceError {
                    Text("상태 갱신 실패: \(error)")
                        .font(.caption)
                        .foregroundStyle(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                }
                HStack {
                    Button {
                        Task { await model.createInvitation(relayAddress: relayAddress, hostKey: hostKey) }
                    } label: {
                        if model.isBusy { ProgressView().controlSize(.small) }
                        Label("페어링 코드 만들기", systemImage: "qrcode")
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(model.isBusy || !hasRelayAddress || hostKey.count < 32)
                    if !hasRelayAddress || hostKey.count < 32 {
                        Text("설정에서 서버 주소와 호스트 등록 키를 입력하세요.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                if let invite = model.invitation {
                    HStack(alignment: .center, spacing: 12) {
                        VStack(alignment: .leading, spacing: 5) {
                            Text(invite.code)
                                .font(.system(.title3, design: .monospaced).weight(.semibold))
                                .textSelection(.enabled)
                                .accessibilityLabel("페어링 코드 \(invite.code)")
                            Text("만료 \(invite.expiresAt.formatted(date: .omitted, time: .shortened))")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                    }
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(nsColor: .controlBackgroundColor))
                    .clipShape(RoundedRectangle(cornerRadius: 7))
                }

                Divider()
                HStack {
                    Text("연결 요청")
                        .font(.headline)
                    Spacer()
                    Button("새로 고침") { Task { await model.refreshHostDevices(relayAddress: relayAddress) } }
                        .disabled(model.isBusy || !hasRelayAddress)
                }
                if model.hostDevices.isEmpty {
                    Text("대기 중인 연결 요청이 없습니다.")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                } else {
                    VStack(spacing: 0) {
                        ForEach(model.hostDevices) { device in
                            hostDeviceRow(device)
                            if device.id != model.hostDevices.last?.id { Divider() }
                        }
                    }
                }
                Divider()
                sessionApprovalSection
            }
            .padding(.top, 4)
        }
    }

    private var sessionApprovalSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("세션 연결 요청").font(.headline)
                Spacer()
                Button("새로 고침") { Task { await model.refreshHostDevices(relayAddress: relayAddress) } }
                    .accessibilityIdentifier("refresh-session-approvals")
                    .disabled(model.isBusy || !hasRelayAddress)
            }
            Text("페어링된 기기라도 세션마다 별도로 승인해야 연결할 수 있습니다.")
                .font(.callout)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if let status = model.sessionApprovalStatus {
                Text(status)
                    .font(.callout)
                    .accessibilityLabel(status)
                    .accessibilityIdentifier("session-approval-status")
            } else if model.pendingSessionApprovals.isEmpty {
                Text("대기 중인 세션 요청이 없습니다.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("session-approval-empty")
            }
            if let error = model.sessionApprovalError {
                Label("세션 요청 갱신 실패: \(error)", systemImage: "exclamationmark.triangle")
                    .font(.caption)
                    .foregroundStyle(.orange)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("session-approval-error")
            }
            ForEach(Array(model.pendingSessionApprovals.enumerated()), id: \.element.id) { index, challenge in
                sessionApprovalRow(challenge, keyboardShortcutNumber: index + 1)
                if challenge.id != model.pendingSessionApprovals.last?.id { Divider() }
            }
            if !model.activeHostSessions.isEmpty {
                Divider()
                Text("활성 세션").font(.headline)
                ForEach(model.activeHostSessions) { session in
                    activeSessionRow(session)
                    if session.id != model.activeHostSessions.last?.id { Divider() }
                }
            }
        }
        .accessibilityElement(children: .contain)
    }

    private func activeSessionRow(_ session: DirectoryActiveHostSession) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "desktopcomputer")
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text("기기 \(session.clientID.prefix(12))")
                    .font(.body.weight(.medium))
                Text("승인된 세션 · 만료 \(Date(timeIntervalSince1970: TimeInterval(session.expiresAt)).formatted(date: .omitted, time: .shortened))")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 8)
            if isHostBusy {
                Text("현재 연결 중")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            } else {
                Button("세션 재개") {
                    Task { await onSessionResumed?(session) }
                }
                .accessibilityIdentifier("resume-session-\(session.sessionID)")
                .disabled(model.isBusy || onSessionResumed == nil)
                Button(
                    model.sessionTerminationRetries.contains(session.sessionID) ? "종료 다시 시도" : "세션 종료",
                    role: .destructive
                ) {
                    Task {
                        await model.endApprovedSession(
                            sessionID: session.sessionID,
                            pairID: session.pairID,
                            relayAddress: relayAddress
                        )
                    }
                }
                .accessibilityIdentifier("end-session-\(session.sessionID)")
                .disabled(model.isBusy)
            }
        }
        .padding(.vertical, 9)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("active-session-row-\(session.sessionID)")
    }

    private func sessionApprovalRow(
        _ challenge: DirectorySessionApprovalChallenge,
        keyboardShortcutNumber: Int
    ) -> some View {
        let clientLabel = String(challenge.clientID.prefix(12))
        return HStack(spacing: 10) {
            Image(systemName: "laptopcomputer.and.arrow.down")
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text("기기 \(clientLabel)에서 연결 요청")
                    .font(.body.weight(.medium))
                    .lineLimit(2)
                    .accessibilityIdentifier("session-request-\(challenge.sessionID)")
                Text("승인 대기 중 · 만료 \(Date(timeIntervalSince1970: TimeInterval(challenge.expiresAt)).formatted(date: .omitted, time: .shortened))")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 8)
            SessionApprovalActions(
                model: model,
                challenge: challenge,
                relayAddress: relayAddress,
                isHostBusy: isHostBusy,
                keyboardShortcutNumber: keyboardShortcutNumber,
                onSessionApproved: onSessionApproved
            )
        }
        .padding(.vertical, 9)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("session-approval-row-\(challenge.sessionID)")
    }

    private func hostDeviceRow(_ device: DirectoryDevice) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "laptopcomputer")
                .foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 3) {
                Text("기기 \(device.clientID.prefix(12))")
                    .font(.body.weight(.medium))
                Text(device.state == "pending" ? "승인 대기" : device.state == "approved" ? "승인됨" : "취소됨")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            if device.state == "pending" {
                Button("승인") { Task { await model.approve(pairID: device.id, relayAddress: relayAddress) } }
                    .buttonStyle(.borderedProminent)
                    .disabled(model.isBusy)
            }
            if device.state == "pending" || device.state == "approved" {
                Button("취소", role: .destructive) { Task { await model.revoke(pairID: device.id, relayAddress: relayAddress) } }
                    .disabled(model.isBusy)
            }
        }
        .padding(.vertical, 9)
    }

    private var pairHostSection: some View {
        GroupBox("다른 PC 등록") {
            VStack(alignment: .leading, spacing: 12) {
                Text("다른 기기에서 만든 페어링 코드를 입력해 이 Mac의 PC 목록에 추가합니다.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                HStack(spacing: 10) {
                    TextField("페어링 코드", text: $pairingCode)
                        .textFieldStyle(.roundedBorder)
                        .autocorrectionDisabled()
                    TextField("표시 이름", text: $displayName)
                        .textFieldStyle(.roundedBorder)
                }
                HStack {
                    Button("PC 등록") {
                        Task {
                            await model.pair(code: pairingCode, displayName: displayName, relayAddress: relayAddress)
                            if model.errorMessage == nil { pairingCode = "" }
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(model.isBusy || !hasRelayAddress || pairingCode.isEmpty || displayName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    Spacer()
                }
            }
            .padding(.top, 4)
        }
    }

    private var savedHostsSection: some View {
        GroupBox("내 PC 목록") {
            VStack(alignment: .leading, spacing: 10) {
                HStack {
                    Text("이 목록은 이 Mac 사용자에게만 저장됩니다.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                    Button("상태 새로 고침") { Task { await model.refreshSavedHosts() } }
                        .disabled(model.isBusy || model.savedHosts.isEmpty)
                }
                if model.savedHosts.isEmpty {
                    Text("아직 등록한 PC가 없습니다.")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                } else {
                    VStack(spacing: 0) {
                        ForEach(model.savedHosts) { host in
                            savedHostRow(host)
                            if host.id != model.savedHosts.last?.id { Divider() }
                        }
                    }
                }
            }
            .padding(.top, 4)
        }
    }

    private func savedHostRow(_ host: PairedHost) -> some View {
        let status = model.savedStatuses[host.pairID]
        return HStack(spacing: 10) {
            Image(systemName: "desktopcomputer")
                .foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 3) {
                Text(host.displayName).font(.body.weight(.medium))
                Text(savedStatusLabel(status, error: model.savedStatusErrors[host.pairID]))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            Button("목록에서 삭제", role: .destructive) { model.forget(pairID: host.pairID) }
                .disabled(model.isBusy)
        }
        .padding(.vertical, 9)
    }

    private func savedStatusLabel(_ status: DirectoryPairingStatus?, error: String?) -> String {
        if let error { return "상태 확인 실패: \(error)" }
        guard let status else { return "상태 확인 전" }
        let state = status.state == "approved" ? "승인됨" : status.state == "revoked" ? "취소됨" : "승인 대기"
        let presence = status.presence == "online" ? "온라인" : "오프라인"
        return "\(state) · \(presence)"
    }
}

struct SessionApprovalActions: View {
    @ObservedObject var model: PairingManager
    @AccessibilityFocusState private var feedbackHasAccessibilityFocus: Bool
    @State private var actionAvailabilityMessage: String?
    let challenge: DirectorySessionApprovalChallenge
    let relayAddress: String
    let isHostBusy: Bool
    var keyboardShortcutNumber = 1
    let onSessionApproved: ((DirectorySessionApprovalChallenge, String) async -> Void)?

    var body: some View {
        let clientLabel = String(challenge.clientID.prefix(12))
        let retryDecision = model.sessionDecisionToRetry(sessionID: challenge.sessionID)
        VStack(alignment: .leading, spacing: 8) {
            if isHostBusy {
                Text("현재 다른 화면 공유를 종료한 뒤 세션을 승인할 수 있습니다.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("session-approval-host-busy")
            }
            if let actionAvailabilityMessage {
                Text(actionAvailabilityMessage)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("session-approval-action-feedback")
                    .accessibilityFocused($feedbackHasAccessibilityFocus)
            }
            HStack(spacing: 10) {
                if retryDecision != false {
                    Button(approvalButtonTitle(retryDecision: retryDecision)) {
                        guard !showActionAvailabilityMessage() else { return }
                        actionAvailabilityMessage = nil
                        feedbackHasAccessibilityFocus = false
                        Task {
                            guard !showActionAvailabilityMessage() else { return }
                            let decision = await model.decideSession(sessionID: challenge.sessionID, relayAddress: relayAddress, approve: true)
                            guard decision?.state == "approved",
                                  let authorization = model.takeHostSessionAuthorization(sessionID: challenge.sessionID) else { return }
                            await onSessionApproved?(challenge, authorization)
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .accessibilityLabel("기기 \(clientLabel) 세션 요청 승인")
                    .accessibilityHint(
                        actionAvailabilityMessage
                            ?? actionUnavailableReason
                            ?? shortcutHint(modifier: "⌘⌥")
                    )
                    .accessibilityIdentifier("approve-session-\(challenge.sessionID)")
                    .focusable(true)
                    .modifier(OptionalKeyboardShortcut(key: keyboardShortcutKey, modifiers: [.command, .option]))
                    .opacity(model.isBusy || isHostBusy ? 0.55 : 1)
                    .accessibilityHidden(false)
                }
                if retryDecision != true {
                    Button(denialButtonTitle(retryDecision: retryDecision), role: .destructive) {
                        guard !showActionAvailabilityMessage() else { return }
                        actionAvailabilityMessage = nil
                        feedbackHasAccessibilityFocus = false
                        Task {
                            guard !showActionAvailabilityMessage() else { return }
                            _ = await model.decideSession(sessionID: challenge.sessionID, relayAddress: relayAddress, approve: false)
                        }
                    }
                    .accessibilityLabel("기기 \(clientLabel) 세션 요청 거절")
                    .accessibilityHint(
                        actionAvailabilityMessage
                            ?? actionUnavailableReason
                            ?? shortcutHint(modifier: "⌘⌃")
                    )
                    .accessibilityIdentifier("deny-session-\(challenge.sessionID)")
                    .focusable(true)
                    .modifier(OptionalKeyboardShortcut(key: keyboardShortcutKey, modifiers: [.command, .control]))
                    .opacity(model.isBusy || isHostBusy ? 0.55 : 1)
                    .accessibilityHidden(false)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .onChange(of: actionUnavailableReason) { _, reason in
            guard actionAvailabilityMessage != nil else { return }
            actionAvailabilityMessage = reason
            feedbackHasAccessibilityFocus = reason != nil
        }
    }

    private var actionUnavailableReason: String? {
        if isHostBusy { return "현재 다른 화면 공유를 종료한 뒤 사용할 수 있습니다." }
        if model.isBusy { return "요청 처리 중입니다." }
        return nil
    }

    private var keyboardShortcutKey: KeyEquivalent? {
        guard (1...9).contains(keyboardShortcutNumber),
              let digit = String(keyboardShortcutNumber).first else { return nil }
        return KeyEquivalent(digit)
    }

    private func approvalButtonTitle(retryDecision: Bool?) -> String {
        let title = retryDecision == true ? "승인 다시 시도" : "승인"
        guard (1...9).contains(keyboardShortcutNumber) else { return title }
        return "\(title) ⌘⌥\(keyboardShortcutNumber)"
    }

    private func denialButtonTitle(retryDecision: Bool?) -> String {
        let title = retryDecision == false ? "거절 다시 시도" : "거절"
        guard (1...9).contains(keyboardShortcutNumber) else { return title }
        return "\(title) ⌘⌃\(keyboardShortcutNumber)"
    }

    private func shortcutHint(modifier: String) -> String {
        guard (1...9).contains(keyboardShortcutNumber) else {
            return "키보드 초점 또는 손쉬운 사용 동작으로 실행"
        }
        return "키보드 단축키 \(modifier)\(keyboardShortcutNumber)"
    }

    private func showActionAvailabilityMessage() -> Bool {
        guard let reason = actionUnavailableReason else { return false }
        actionAvailabilityMessage = reason
        feedbackHasAccessibilityFocus = true
        return true
    }
}

private struct OptionalKeyboardShortcut: ViewModifier {
    let key: KeyEquivalent?
    let modifiers: EventModifiers

    @ViewBuilder
    func body(content: Content) -> some View {
        if let key {
            content.keyboardShortcut(key, modifiers: modifiers)
        } else {
            content
        }
    }
}
