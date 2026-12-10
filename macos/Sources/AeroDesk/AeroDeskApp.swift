import AppKit
import Darwin
import SwiftUI

private struct HostPresenceConfiguration: Equatable {
    let relayAddress: String
    let hostKey: String
}

@main
@MainActor
struct AeroDeskApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @StateObject private var model = HostModel()

    init() { signal(SIGPIPE, SIG_IGN) }

    var body: some Scene {
        WindowGroup("AeroDesk") {
            HostView(model: model, delegate: delegate)
        }
        .windowResizability(.contentSize)
        .commands {
            CommandGroup(replacing: .newItem) {}
            CommandGroup(after: .appInfo) {
                Button("공유 중지") { Task { await model.stop() } }
                    .keyboardShortcut(".", modifiers: [.command, .shift])
                    .disabled(!model.isSharing)
            }
        }
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    var onTerminate: (() -> Void)?
    func applicationWillTerminate(_ notification: Notification) { onTerminate?() }
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

private enum HostPage: String, CaseIterable, Identifiable, Hashable {
    case thisMac = "이 Mac"
    case devices = "기기"
    case remote = "원격 연결"
    case settings = "설정"

    var id: Self { self }
    var symbol: String {
        switch self {
        case .thisMac: return "desktopcomputer"
        case .devices: return "laptopcomputer.and.iphone"
        case .remote: return "rectangle.connected.to.line.below"
        case .settings: return "gearshape"
        }
    }
}

@MainActor
private struct HostView: View {
    @ObservedObject var model: HostModel
    let delegate: AppDelegate
    @StateObject private var pairing = PairingManager()
    @StateObject private var viewer = ViewerSessionManager()
    @State private var selectedPage: HostPage? = .thisMac

    var body: some View {
        NavigationSplitView {
            List(HostPage.allCases, selection: $selectedPage) { page in
                Label(page.rawValue, systemImage: page.symbol).tag(page)
            }
            .listStyle(.sidebar)
            .navigationSplitViewColumnWidth(min: 155, ideal: 170, max: 210)
        } detail: {
            Group {
                if selectedPage == .settings {
                    settingsView
                } else if selectedPage == .devices {
                    PairingManagementView(
                        model: pairing,
                        relayAddress: model.relayAddress,
                        hostKey: model.hostKey,
                        isHostBusy: model.isSharing || model.isBusy,
                        onSessionApproved: { challenge, authorization in
                            await model.startPairedSession(
                                sessionID: challenge.sessionID,
                                pairID: challenge.pairID,
                                authorization: authorization
                            ) {
                                await pairing.endApprovedSession(
                                    sessionID: challenge.sessionID,
                                    pairID: challenge.pairID,
                                    relayAddress: model.relayAddress
                                )
                            }
                        },
                        onSessionResumed: { session in
                            await model.startPairedSession(
                                sessionID: session.sessionID,
                                pairID: session.pairID,
                                authorization: session.authorization
                            ) {
                                await pairing.endApprovedSession(
                                    sessionID: session.sessionID,
                                    pairID: session.pairID,
                                    relayAddress: model.relayAddress
                                )
                            }
                        }
                    )
                } else if selectedPage == .remote {
                    ViewerSessionView(model: viewer)
                } else {
                    computerView
                }
            }
            .navigationTitle(selectedPage?.rawValue ?? "이 Mac")
            .toolbar {
                ToolbarItem(placement: .automatic) {
                    HStack(spacing: 7) {
                        Circle()
                            .fill(model.isConnected ? Color.green : (model.isSharing ? Color.blue : Color.secondary))
                            .frame(width: 6, height: 6)
                        Text(model.status).font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
        }
        .tint(.blue)
        .preferredColorScheme(.light)
        .frame(width: 800, height: 560)
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            model.refreshPermissions()
        }
        .onAppear {
            delegate.onTerminate = {
                model.stopImmediately()
                viewer.stopImmediately()
            }
            model.refreshPermissions()
            pairing.loadSavedHosts()
            viewer.loadSavedHosts()
        }
        .task(id: HostPresenceConfiguration(relayAddress: model.relayAddress, hostKey: model.hostKey)) {
            await pairing.maintainHostPresence(relayAddress: model.relayAddress, hostKey: model.hostKey)
        }
    }

    private var computerView: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                HStack {
                    Text("PC").font(.headline)
                    Spacer()
                    Button { Task { await model.loadDisplays() } } label: {
                        Label("화면 새로 고침", systemImage: "arrow.clockwise")
                    }
                    .disabled(model.isSharing || model.isBusy)
                }

                VStack(alignment: .leading, spacing: 0) {
                    HStack(spacing: 18) {
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 46, weight: .light))
                            .foregroundStyle(Color(nsColor: .secondaryLabelColor))
                            .frame(width: 96, height: 86)
                            .background(Color(nsColor: .controlBackgroundColor))
                            .clipShape(RoundedRectangle(cornerRadius: 7))
                        VStack(alignment: .leading, spacing: 6) {
                            Text(Host.current().localizedName ?? "이 Mac")
                                .font(.title3.weight(.semibold))
                                .lineLimit(1)
                            Text("이 컴퓨터의 화면 공유")
                                .font(.subheadline).foregroundStyle(.secondary)
                            if model.isSharing {
                                Text(model.isConnected ? "사용자 연결됨" : "사용자 접속 대기 중")
                                    .font(.caption).foregroundStyle(.blue)
                            }
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(18)

                    Divider()

                    VStack(alignment: .leading, spacing: 16) {
                        HStack {
                            Text("공유할 화면").foregroundStyle(.secondary)
                            Spacer()
                            Button("화면 새로 고침", systemImage: "arrow.clockwise") {
                                Task { await model.loadDisplays() }
                            }
                            .disabled(model.isBusy)
                        }
                        if model.displays.isEmpty {
                            Text("화면을 불러오세요").foregroundStyle(.secondary)
                        } else {
                            ForEach(Array(model.displays.enumerated()), id: \.element.displayID) { index, display in
                                Toggle("화면 \(index + 1) · \(display.width) × \(display.height)",
                                       isOn: Binding(
                                        get: { model.selectedDisplayIDs.contains(display.displayID) },
                                        set: { model.setScreenSelected(display.displayID, selected: $0) }
                                       ))
                                    .disabled(model.isBusy)
                            }
                        }
                        Toggle("시스템 오디오 공유", isOn: $model.shareSystemAudio)
                            .toggleStyle(.switch)
                            .controlSize(.small)
                            .accessibilityIdentifier("share-system-audio")
                            .disabled(model.isBusy || (model.isSharing && !model.isSystemAudioCaptureRunning))
                        Text(model.isSharing && !model.isSystemAudioCaptureRunning
                             ? "오디오 공유는 다음 화면 공유를 시작할 때 켤 수 있습니다."
                             : "켜면 이 Mac의 시스템 소리를 연결된 viewer로 전송합니다.")
                            .font(.caption).foregroundStyle(.secondary)
                        Toggle("키보드 및 마우스 제어 허용", isOn: $model.allowControl)
                            .toggleStyle(.switch)
                            .controlSize(.small)
                            .disabled(!model.isSharing || !model.inputPermission)
                        if model.isSharing {
                            HStack {
                                Text("전송 품질").foregroundStyle(.secondary)
                                Spacer()
                                Text("\(Double(model.targetBitrate) / 1_000_000, specifier: "%.1f") Mbps 목표")
                                    .foregroundStyle(.secondary)
                            }.font(.caption)
                        }
                    }
                    .padding(18)

                    Divider()

                    HStack(spacing: 10) {
                        if model.isSharing {
                            if !model.viewerLink.isEmpty {
                                Button(model.linkCopied ? "링크 복사됨" : "접속 링크 복사", action: model.copyLink)
                                    .buttonStyle(.borderedProminent)
                            }
                            if model.isConnected {
                                if model.viewerLink.isEmpty {
                                    Button("세션 종료", role: .destructive) { Task { await model.stop() } }
                                } else {
                                    Button("접속 종료", action: model.disconnectViewer)
                                }
                            }
                            Spacer()
                            Button("공유 중지", role: .destructive) { Task { await model.stop() } }
                        } else {
                            Button { Task { await model.start() } } label: {
                                HStack(spacing: 7) {
                                    if model.isBusy { ProgressView().controlSize(.small) }
                                    Text(model.isBusy ? "준비 중…" : "공유 시작")
                                }
                            }
                            .buttonStyle(.borderedProminent)
                            .disabled(model.isBusy || pairing.isBusy)
                            Spacer()
                            Button("연결 설정") { selectedPage = .settings }
                        }
                    }
                    .padding(14)
                }
                .background(Color(nsColor: .textBackgroundColor))
                .clipShape(RoundedRectangle(cornerRadius: 9))
                .overlay(RoundedRectangle(cornerRadius: 9).stroke(Color(nsColor: .separatorColor), lineWidth: 0.5))

                if model.isSharing {
                    Label(
                        model.viewerLink.isEmpty
                            ? "페어링된 기기의 세션 승인으로 화면을 공유하고 있습니다."
                            : "접속 링크가 있는 사람은 화면을 볼 수 있습니다. 공유 중지 시 링크가 만료됩니다.",
                        systemImage: "info.circle"
                    )
                        .font(.caption).foregroundStyle(.secondary)
                } else if model.relayAddress.isEmpty || model.hostKey.count < 32 {
                    HStack(spacing: 8) {
                        Image(systemName: "info.circle").foregroundStyle(.secondary)
                        Text("공유 전에 서버 연결 설정을 완료하세요.")
                            .font(.callout).foregroundStyle(.secondary)
                        Spacer()
                        Button("설정 열기") { selectedPage = .settings }
                    }
                }
                errorNotice
            }
            .padding(24)
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var settingsView: some View {
        Form {
            Section("서버 연결") {
                LabeledContent("서버 주소") {
                    TextField("https://remote.example.com", text: $model.relayAddress)
                        .textFieldStyle(.roundedBorder)
                }
                LabeledContent("호스트 등록 키") {
                    SecureField("서버에 설정한 등록 키", text: $model.hostKey)
                        .textFieldStyle(.roundedBorder)
                }
                Text("등록 키는 앱을 종료하면 삭제됩니다.")
                    .font(.caption).foregroundStyle(.secondary)
            }
            .disabled(model.isSharing || model.isBusy)

            Section("macOS 권한") {
                permissionRow("화면 녹화", granted: model.screenPermission, action: model.requestScreenPermission)
                permissionRow("손쉬운 사용", granted: model.inputPermission, action: model.requestInputPermission)
                Text("화면 보기에 화면 녹화 권한, 원격 제어에 손쉬운 사용 권한이 필요합니다.")
                    .font(.caption).foregroundStyle(.secondary)
            }

            Section("공유") {
                LabeledContent("최대 해상도", value: "1920 × 1080")
                LabeledContent("최대 프레임 속도", value: "60 fps")
                LabeledContent("공유 중지 단축키", value: "⌘⇧. (AeroDesk 활성화 시)")
            }
            errorNotice
        }
        .formStyle(.grouped)
    }

    @ViewBuilder
    private var errorNotice: some View {
        if let error = model.errorMessage {
            Label(error, systemImage: "exclamationmark.triangle")
                .font(.callout).foregroundStyle(.orange)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private func permissionRow(_ title: String, granted: Bool, action: @escaping () -> Void) -> some View {
        HStack {
            Text(title)
            Spacer()
            if granted {
                Label("허용됨", systemImage: "checkmark.circle.fill")
                    .font(.caption).foregroundStyle(.secondary)
            } else {
                Button("권한 허용", action: action).controlSize(.small)
            }
        }
    }
}
