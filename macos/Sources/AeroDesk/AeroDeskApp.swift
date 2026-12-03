import AppKit
import Darwin
import SwiftUI

@main
@MainActor
struct AeroDeskApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @StateObject private var model = HostModel()

    init() { signal(SIGPIPE, SIG_IGN) }

    var body: some Scene {
        WindowGroup("AeroDesk") {
            HostView(model: model)
                .onAppear {
                    delegate.onTerminate = { model.stopImmediately() }
                    model.refreshPermissions()
                }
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

@MainActor
private struct HostView: View {
    @ObservedObject var model: HostModel

    var body: some View {
        VStack(alignment: .leading, spacing: 22) {
            HStack(alignment: .top, spacing: 14) {
                Image(systemName: "display.2")
                    .font(.system(size: 30, weight: .medium))
                    .foregroundStyle(.teal)
                    .frame(width: 54, height: 54)
                    .background(.teal.opacity(0.10), in: RoundedRectangle(cornerRadius: 14))
                VStack(alignment: .leading, spacing: 4) {
                    Text("AeroDesk").font(.system(size: 28, weight: .semibold, design: .rounded))
                    Text("어디서든, 내 Mac으로").foregroundStyle(.secondary)
                }
                Spacer()
                Text("PREVIEW 0.1").font(.caption2.weight(.semibold))
                    .foregroundStyle(.secondary).padding(.top, 8)
            }

            HStack(spacing: 9) {
                Circle().fill(model.isConnected ? Color.green : (model.isSharing ? Color.orange : Color.secondary))
                    .frame(width: 8, height: 8)
                Text(model.status).font(.subheadline.weight(.medium))
                Spacer()
                if model.isSharing {
                    Text("H.264 · \(Double(model.targetBitrate) / 1_000_000, specifier: "%.1f") Mbps 목표")
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
            .padding(14)
            .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 10))

            VStack(alignment: .leading, spacing: 14) {
                Text("연결 설정").font(.headline)
                LabeledContent("중계 서버") {
                    TextField("https://remote.example.com", text: $model.relayAddress)
                        .textFieldStyle(.roundedBorder)
                }
                LabeledContent("호스트 등록 키") {
                    SecureField("서버에 설정한 등록 키", text: $model.hostKey)
                        .textFieldStyle(.roundedBorder)
                }
                HStack {
                    Text("공유할 화면")
                    Spacer()
                    if model.displays.isEmpty {
                        Text("권한 허용 후 화면을 불러오세요").foregroundStyle(.secondary).font(.caption)
                    } else {
                        Picker("공유할 화면", selection: $model.selectedDisplayID) {
                            ForEach(Array(model.displays.enumerated()), id: \.element.displayID) { index, display in
                                Text("화면 \(index + 1) · \(display.width) × \(display.height)")
                                    .tag(display.displayID)
                            }
                        }.labelsHidden().frame(maxWidth: 250)
                    }
                    Button { Task { await model.loadDisplays() } } label: {
                        Image(systemName: "arrow.clockwise")
                    }.help("화면 목록 불러오기")
                }
                Text("등록 키와 접속 토큰은 디스크에 저장하지 않습니다.")
                    .font(.caption).foregroundStyle(.secondary)
            }.disabled(model.isSharing || model.isBusy)

            Divider()

            VStack(alignment: .leading, spacing: 12) {
                permissionRow("화면 녹화", granted: model.screenPermission, action: model.requestScreenPermission)
                permissionRow("손쉬운 사용", granted: model.inputPermission, action: model.requestInputPermission)
                Toggle("원격 키보드와 마우스 허용", isOn: $model.allowControl)
                    .disabled(!model.isSharing || !model.inputPermission)
                Text("양쪽에서 제어를 켜야 입력이 전달됩니다. 이 앱에서 ⌘⇧. 키로 공유를 중지할 수 있습니다.")
                    .font(.caption).foregroundStyle(.secondary)
            }

            if let error = model.errorMessage {
                Label(error, systemImage: "exclamationmark.triangle")
                    .font(.callout).foregroundStyle(.orange)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(.orange.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))
            }

            if model.isSharing {
                VStack(alignment: .leading, spacing: 9) {
                    Label("접속 링크가 있는 사람은 화면을 볼 수 있습니다", systemImage: "link")
                        .font(.subheadline.weight(.medium))
                    Text("신뢰하는 사람에게만 전달하세요. 공유를 중지하면 링크가 만료됩니다.")
                        .font(.caption).foregroundStyle(.secondary)
                    HStack {
                        Button(model.linkCopied ? "복사됨" : "접속 링크 복사", action: model.copyLink)
                            .buttonStyle(.borderedProminent).tint(.teal)
                        if model.isConnected {
                            Button("현재 접속 종료", action: model.disconnectViewer)
                        }
                        Spacer()
                        Button("공유 중지", role: .destructive) { Task { await model.stop() } }
                    }
                }
            } else {
                Button { Task { await model.start() } } label: {
                    HStack {
                        Spacer()
                        if model.isBusy { ProgressView().controlSize(.small) }
                        Text(model.isBusy ? "준비 중…" : "이 Mac 공유 시작").fontWeight(.semibold)
                        Spacer()
                    }.padding(.vertical, 6)
                }
                .buttonStyle(.borderedProminent).tint(.teal)
                .disabled(model.isBusy)
            }
            Text("현재 로그인한 Mac 화면을 공유합니다 · 최대 1080p / 60fps")
                .font(.caption).foregroundStyle(.tertiary)
        }
        .padding(28)
        .frame(width: 570)
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            model.refreshPermissions()
        }
    }

    private func permissionRow(_ title: String, granted: Bool, action: @escaping () -> Void) -> some View {
        HStack {
            Label(title, systemImage: granted ? "checkmark.circle.fill" : "circle")
                .foregroundStyle(granted ? Color.primary : Color.secondary)
            Spacer()
            if granted {
                Text("허용됨").font(.caption).foregroundStyle(.secondary)
            } else {
                Button("권한 허용", action: action).controlSize(.small)
            }
        }
    }
}
