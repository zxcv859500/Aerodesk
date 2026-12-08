import AeroDeskCore
import AppKit
import SwiftUI

@MainActor
struct PairingManagementView: View {
    @ObservedObject var model: PairingManager
    let relayAddress: String
    let hostKey: String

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
            }
            .padding(.top, 4)
        }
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
