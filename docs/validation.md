# 검증 계획

이 문서는 확인 방법과 미검증 범위를 구분합니다. 소스가 빌드되거나 합성 영상이
브라우저에 표시된 사실은 실제 OS 데스크톱의 전체 동작을 검증한 결과가 아닙니다.
CI 실행 결과와 실기기 기록은 커밋, OS, 하드웨어, 브라우저 버전과 함께 남깁니다.
GitHub Actions 저장공간을 사용할 수 없는 경우에는 저장소의
[`azure-pipelines.yml`](../azure-pipelines.yml)을 Azure Pipelines에 연결합니다.

## 실행한 검증

### AD-039 다운로드·쉬운 설치·Windows pairing 가상 검증 (2026-12-10)

PR [#94](https://github.com/zxcv859500/Aerodesk/pull/94)의 검증된 head
`84de257e1801202fb26678130d6500e62727fb9d`는 squash merge commit
`6df62a410567341872e5fae45ec4d53d09bb849d`로 병합됐고, `origin/main`에서 같은 SHA를
확인했습니다. README와 [`설치 안내`](installation.md)는 Releases 링크, Windows·macOS별 다운로드,
짧은 단계별 설치·첫 실행·pairing·업데이트·제거 방법을 제공합니다.

Actions PR run [#524](https://github.com/zxcv859500/Aerodesk/actions/runs/48585550292)에서 Linux,
Windows, macOS job이 모두 성공했습니다. Windows hosted runner는 WPF build와 UI Automation으로 PC 등록
dialog의 성공·HTTP 404·network error·retry, 1회 코드가 프로세스 인수에 포함되지 않는 점을 확인했습니다.
가짜 helper로 UI 흐름을 시험했고, Go directory/CLI 통합 시험은 invitation redeem 뒤 기기 목록 저장·조회와
코드 미저장을 확인했습니다. Windows installer 설치·업데이트·제거, pairing data와 Credential Manager 보존도
통과했습니다. macOS hosted runner는 Swift/Core 계약 테스트, Apple Silicon 앱과 DMG build, DMG mount·앱 복사·
교체·제거를 통과했습니다. 이 runner에서 macOS GUI launch는 수행하지 않았습니다.

같은 head의 수동 workflow-dispatch run [#525](https://github.com/zxcv859500/Aerodesk/actions/runs/48587785768)
에서도 세 OS job이 성공했습니다. `validate-release-assets`는 Windows/macOS installer artifact를 다운로드하고
`SHA256SUMS`를 만들어 두 파일의 checksum이 모두 `OK`임을 확인했습니다. `publish-release`는 실행하지 않았습니다.
임시 Actions artifact 두 개는 검사 뒤 삭제했습니다.

독립 리뷰에서 만료 초대의 HTTP 404 응답과 UI 기대값 불일치를 발견해 수정했습니다
([1차 리뷰와 수정](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591791877)). 같은 리뷰어는
고친 head에서 남은 실행 가능 발견 사항이 없다고 확인했고
([재리뷰](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591791233)), 최종 AD-039 설치 기준을
구체화한 head도 확인했습니다 ([최종 리뷰](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591854675)).

2026-12-10 당시에는 실제 버전 tag나 공개 GitHub Release를 만들지 않아 `publish-release`와 Releases 다운로드를
검증하지 않았고, AD-039를 열어 두었습니다. unsigned 패키지의 서명·공증과 SmartScreen/Gatekeeper 신뢰는 AD-008에
남고, headless macOS GUI launch도 확인하지 않았습니다.

2026-12-11 `v0.1.0` tag가 main에 병합된 commit `0cf4a337e03d1804327944a1298ad507b8532dcd`를 가리키도록 생성했습니다.
Tag Actions run [#48707000441](https://github.com/zxcv859500/Aerodesk/actions/runs/48707000441)은 Linux·Windows·macOS
검증, installer lifecycle, `SHA256SUMS` 생성·검증과 `publish-release`를 모두 통과했습니다. GitHub에 공개된
[unsigned preview Release](https://github.com/zxcv859500/Aerodesk/releases/tag/v0.1.0)는 prerelease이며 release notes에
서명되지 않은 패키지 경고를 표시합니다. 공개 asset URL에서 인증 없이 Windows installer, macOS DMG, `SHA256SUMS`를
내려받았습니다. 배포된 `SHA256SUMS`로 `sha256sum -c`를 실행해 두 installer 모두 `OK`임을 확인했습니다.
Windows installer SHA-256은 `c71d3892257d10402bff651f74f5e6edcb1fff752600659567b8f1c4b37f4321`, macOS DMG SHA-256은
`a33986a06ef7b7657bec60ecf5e73b4f78b3b2b3080f9db3e24ce9d2728aa16f`입니다. 공개 다운로드 경로와 가상 설치 검증을
완료해 AD-039를 체크했습니다. Package signing/notarization, SmartScreen/Gatekeeper 신뢰는 AD-008에 남습니다.

2026-12-22 `v0.1.1` annotated tag는 main commit `3dca3e4c678abe618effbe53d61727be5a08188c`를 가리킵니다.
Tag Actions run [#51181275645](https://github.com/zxcv859500/Aerodesk/actions/runs/51181275645)의 Linux·Windows·macOS
build/test, Windows installer lifecycle, macOS DMG lifecycle, checksum 검증과 `publish-release`가 모두 성공했습니다.
공개 [v0.1.1 unsigned preview Release](https://github.com/zxcv859500/Aerodesk/releases/tag/v0.1.1)는 prerelease이며
서명되지 않은 파일에 대한 경고를 표시합니다. 공개 URL에서 Windows installer (53,049,827 bytes), macOS arm64 DMG
(6,771,179 bytes), `SHA256SUMS`를 내려받았습니다. `sha256sum -c SHA256SUMS`는 두 installer 모두 `OK`였습니다.
Windows installer SHA-256은 `d2ec3575136e32a4783909681370e3394f770f90e9a8ef75ed1bf56fcb6a6d20`, macOS DMG SHA-256은
`5674cdf9fbf5d0b70a019836288f63c6fd1ce1fbda2ce7ee9752ec03aa182a13`입니다. 이 결과는 CI 가상 검증과 공개 파일
무결성을 확인하며, 실제 기기 신뢰 경고와 OS 동작을 확인한 것은 아닙니다. 서명·공증 및 SmartScreen/Gatekeeper 신뢰는
AD-008에 남습니다.

### AD-035 Windows paired-session client 가상 검증 (2026-12-10)

Cloud Linux에서 Docker Go 1.27.4 runner로 `go vet ./...`와 `go test -race ./...`가
통과했습니다. relay Origin 회귀 시험은 예약된 `.invalid` Origin을 viewer 세션에만 허용하고,
임의 Origin의 업그레이드 거부, 같은 Origin의 host 역할 거부, legacy bearer-link 양쪽 역할의 거부를
확인합니다. 추가 relay 회귀 시험은 host보다 먼저 접속한 native viewer가 offer를 보내도 서버가
panic하지 않고 연결을 닫으며, host 접속 후 viewer가 재접속하면 offer 전달이 가능함을 확인합니다.
CLI/API 시험은 JSON 기기 목록과
디렉터리 URL, 승인된 pair의 session request/status/cancel, viewer grant의 메모리 반환, 호스트 identity 변경
차단, final response 유실 뒤 같은 session ID 조회·취소를 확인합니다. `npm --prefix web test` 21개와
`node --check web/app.js` 및 `node --check web/windows-viewer.js`도 통과했습니다. 입력 계약은 JSON escape 뒤
16 KiB를 넘는 최대 8 KiB clipboard text를 Go·Swift·브라우저 경로에서 허용하도록 control envelope을
64 KiB로 제한합니다. Windows viewer 단위 검사는 escaped clipboard payload, backpressure 시 무한 재진입 방지,
초기 연결 실패, ICE gathering timeout, 연결 후 장애에서 승인된 session ID를 유지하는 bounded reconnect를 확인합니다. Playwright 합성 H.264 direct 경로는 1280×720
100프레임, forced-TURN 경로는 97프레임을 디코드했고, 키보드·포인터·휠, 보기 전용 기본값, 8 KiB 텍스트,
release, 초기 연결 재시도, established reconnect 및 TURN 자격 증명 갱신 검사를 통과했습니다.

Linux .NET SDK 10.0.405에서 `dotnet build windows/AeroDesk.WindowsClient.UiChecks/AeroDesk.WindowsClient.UiChecks.csproj
--configuration Release -p:EnableWindowsTargeting=true`가 warning/error 없이 Windows 타깃 WPF 앱과 UI 검사 코드를 빌드했습니다.
Go client를 `GOOS=windows GOARCH=amd64`로 빌드한 뒤 `dotnet publish windows/AeroDesk.WindowsClient/AeroDesk.WindowsClient.csproj
--configuration Release --runtime win-x64 --self-contained false`로 Windows 앱 publish를 만들었습니다.
publish 디렉터리에서 `aerodesk-client.exe`, `web/windows-viewer.js`와 입력·protocol 자산을 확인했습니다.

GitHub Actions run [48497054239](https://github.com/zxcv859500/Aerodesk/actions/runs/48497054239), head
`5fb9ccd077ecc3cb21f1874d662d189014a2680a`에서 Linux·Windows·macOS job이 모두 성공했습니다. Windows runner는
WPF 앱을 빌드하고 WebView2 Runtime을 초기화한 뒤 UI Automation 검사를 통과했습니다. 이름·역할·polite live-region,
큰 글자 배치, 키보드만으로 PC 선택→새로 고침→요청·취소, 명시적 clipboard adapter 복사, pending request 중 창 닫기,
취소 실패 중 창 유지와 재시도를 검사했습니다. UI 검사는 fake client와 fake clipboard adapter를 사용합니다.
Windows package publish, Go race suite, 합성 H.264 direct와 TURN E2E도 통과했습니다. Linux와 macOS job도
Go 검사·web 21개와 합성 direct/TURN E2E를 통과했고, macOS는 Swift native identity 테스트와 Apple Silicon 앱 빌드를
통과했습니다. 세 플랫폼 hosted 결과와 별도로 Cloud Linux의 `go test -race ./internal/relay`도 통과했습니다.

이는 가상 runner의 앱·계약 검증입니다. 실제 Windows 사용자 입력 주입, 시스템 clipboard, Narrator 사용감, 실제 host/client
pairing 및 외부망 연결은 확인하지 않았습니다. Linux에서 WPF UI Automation과 WebView2 Runtime은 실행하지 않았고,
가상 결과를 실기기 확인으로 취급하지 않습니다.

PR [#90](https://github.com/zxcv859500/Aerodesk/pull/90)의 최종 문서 head
`e18e6d840437937e149047d886ea5d4e8b048064`에서 Actions run
[48498933884](https://github.com/zxcv859500/Aerodesk/actions/runs/48498933884)의 Linux·Windows·macOS 세 job이
모두 성공했습니다. Windows는 WPF/UI Automation, WebView2 Runtime, win-x64 publish와 direct/TURN 검사를,
macOS는 Swift identity/session 계약, Apple Silicon 앱 빌드와 direct/TURN 검사를 통과했습니다. PR은 독립 리뷰 뒤
squash merge commit `32c703e351312f22abb4fcf256e9597dcff1e5ac`로 병합됐고 GitHub 및 `origin/main`에서 확인했습니다.
실기기 입력·clipboard·Narrator·기기 간 pairing·외부망 확인은 계속 미검증입니다.

### AD-034 macOS paired-session viewer 후속 가상 검증 (2026-12-08)

독립 리뷰에서 나온 pairing host ID/공개키 불일치와 malformed viewer input 오류 검증 문제를
수정한 뒤, Cloud Linux의 Docker Go 1.27 runner에서 `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...`,
`GOOS=windows GOARCH=amd64 go build -buildvcs=false ./...` 및 `git diff --check`가 통과했습니다.
Core 테스트에는 저장된 host ID나 공개키와 다른 pairing을 `/sessions/challenge` 전에 거부하는
검증을 추가했습니다. Viewer 회귀 시험은 loopback WebSocket relay가 `ready`를 보낸 뒤 malformed
input을 전달해 `invalid control event`를 정확히 확인합니다. Windows 교차 빌드는 공통 Go 코드를
검사하며 Windows 앱을 빌드하지 않습니다. 이 실행은 로컬 Docker 결과이며 GitHub status check가
아닙니다. Linux에서는 Swift/macOS를 실행할 수 없습니다. Hosted macOS 결과와 headless UI 제한은
다음 절에 기록합니다.

### AD-034 hosted macOS UI 시험 (2026-12-10)

Actions run [48452775110](https://github.com/zxcv859500/Aerodesk/actions/runs/48452775110),
head `ece24cd4142f92a56e2bae6d4b3be7057ee286a4`, passed Linux and Windows jobs. The macOS job
compiled the Swift app and test targets, and all 20 `AeroDeskCoreTests` passed. The first
`ViewerSessionAccessibilityTests` case could not find its request button in the hosted runner's
accessibility tree and XCTest exited with signal 11; `SessionApprovalAccessibilityTests` did not run.
The actual app archive step was skipped after the failure.

The hosted macOS runner has no interactive AppKit accessibility tree, matching earlier AD-033
attempts. CI now runs `swift build --package-path macos --build-tests`, runs the Core contract suite,
and leaves the accessibility UI suites compiled but unexecuted. Their runtime checks are not counted
as passing. The final PR head `487d0b291e714c6e1c109c7cf75007a0456e3e12` passed all three jobs in
Actions run [48454090507](https://github.com/zxcv859500/Aerodesk/actions/runs/48454090507). macOS also
passed the 20 Core tests, Swift app/test-target compilation, Apple Silicon app build, and synthetic
direct/TURN checks. PR [#89](https://github.com/zxcv859500/Aerodesk/pull/89) was squash-merged as
`4d8835d9fca6017c266474fd851af805ccbdf06d`, verified in `origin/main`. The UI XCTest runtime and
device-specific checks remain unverified.

초기 구현 작업에서 다음 항목을 실행해 통과했습니다.

- Go 1.27: `go test -race ./...`, `go vet ./...`.
- 브라우저 입력/통계/키 호환성 단위 테스트 11개.
- Playwright Chromium에서 합성 H.264 640×360 영상의 실제 디코딩, 보기 전용
  기본값, 키보드·마우스·스크롤 전달, 포커스 이탈 시 입력 해제, 종료·재접속.
- 같은 시험을 직접 연결(`host/host`)과 테스트용 TURN 강제 경유(`relay/relay`)
  두 경로로 실행했습니다. 후보 유형은 선택된 ICE candidate pair에서 확인했습니다.
- Docker 이미지 빌드와 읽기 전용/nonroot 컨테이너의 HTTP·정적 파일 응답,
  Compose 구성 검사, Caddy 설정 검사, coturn 기동 검사.

### Docker 빌드 인증서 검증 (AD-021)

2026-12-04, Apple M2 Mac의 Docker Desktop 29.7.2에서 다음 명령이 성공했습니다.
`golang:1.27-bookworm` 이미지를 새로 받아 빌드했고, `go mod download` 및 정적
엔진 빌드가 통과했습니다. 생성한 이미지를 컨테이너로 실행한 뒤 `/healthz`에서
`ok`, `/`에서 AeroDesk 웹 앱 HTML을 받았으며 검증 컨테이너를 종료·삭제했습니다.

Cloud 가상환경에서는 네트워크 프록시의 승인 CA가 컨테이너에 전달되지 않아 같은
인증서 검증이 실패할 수 있습니다. 이 로컬 성공은 Cloud 프록시 CA 설정을 변경하거나
TLS 검증을 끈 결과가 아니며, 해당 Cloud 실행환경의 프록시 설정은 별도 문제입니다.

클라우드 기본 Chromium에는 WebRTC UDP 차단 관리 정책이 있어, 정책을 변경하지
않고 Playwright의 별도 테스트 브라우저를 사용했습니다. 이 결과는 실제 인터넷
환경이나 M2 Mac 캡처·입력·성능 검증 결과가 아닙니다. macOS 컴파일 결과는
[GitHub Actions](https://github.com/zxcv859500/Aerodesk/actions)에서 커밋별로 확인합니다.

### AD-029 동적 해상도 가상 E2E (2026-12-08)

viewer는 원격 화면 stage의 크기와 `devicePixelRatio`를 읽어 제한된 resize 요청을
제어 채널로 보냅니다. 테스트 host는 이 요청을 받아 640×360과 1280×720 합성 H.264
fixture 사이를 전환합니다. 직접 연결과 강제 TURN 경로 모두에서 브라우저가 새 SPS/PPS와
키프레임을 디코딩해 `videoWidth`/`videoHeight`를 갱신하고, 새 영상 크기 기준 포인터
좌표를 host에 전달하는 것을 확인했습니다. 캡처 큐는 인코더 교체 뒤 늦게 도착한 구 인코더
출력도 폐기하고 마지막 완료 프레임을 새 크기로 바꿔 첫 IDR로 보내도록 구현했습니다.
이 네이티브 콜백·프레임 경로는 Mac 실기기 검증 대기입니다.
강제 TURN은 선택 candidate에서 `relay/relay`를
확인했습니다. `npm --prefix web test` 16/16, Docker `go test -race ./...`, `go vet ./...`,
engine 및 TURN fixture 빌드도 통과했습니다. container 빌드는 Git VCS metadata가 없어
`-buildvcs=false`를 사용했습니다.
PR [#81](https://github.com/zxcv859500/Aerodesk/pull/81)의 최종 head
`d1d079b1e395d0b3ec22415d01f46dd69f80c776`에 대한 Actions run
[47963621860](https://github.com/zxcv859500/Aerodesk/actions/runs/47963621860)은 Linux·Windows·macOS
job 모두 성공했습니다. macOS job은 Swift 앱 빌드와 합성 direct/TURN E2E를 통과했지만
실제 ScreenCaptureKit 및 하드웨어 VideoToolbox 경로는 검증하지 않았습니다.

첫 E2E 실행에서 새 `resolution.js` 모듈이 정적 asset embed 목록과 HTTP allowlist에
빠진 것을 발견해 수정했습니다. 수정 후 direct와 forced-TURN E2E를 모두 다시 통과했습니다.
이 시험은 Go transport와 브라우저 decoder에 합성 스트림을 보내는 가상 검사입니다.
실제 Mac의 ScreenCaptureKit `updateConfiguration`, VideoToolbox 하드웨어 encoder 교체와
복구, Retina/외장 디스플레이, 장시간 반복은 검증하지 않았습니다. 해당 조건은 AD-001에서
Mac을 사용해 확인합니다.

### Cloud Docker 가상 기기 경로 (2026-12-07)

Cloud Linux executor에서 Docker 29.9.2로 실행한 격리 컨테이너에서 commit
`93b85e89c26e9003565e92a4a49dbc9674327fef`의 격리 복사본으로 Go race 테스트,
`go vet`, 두 Go 실행 파일 빌드와 합성 WebRTC E2E를 실행했습니다. 직접 연결
(`npm run test:e2e`)과 테스트용 TURN 강제 경유
(`E2E_TURN=1 npm run test:e2e`)가 모두 통과했고, 각 실행에서 합성 640×360
H.264 영상 60프레임을 브라우저가 디코딩했습니다. 후보 경로도 직접 연결은
`host/host`, TURN 경유는 `relay/relay`로 확인했습니다.

이 가상 경로는 Go 전송 엔진·릴레이·브라우저의 영상·입력 전달과 수동 재접속 흐름을
시험합니다. 네트워크 장애 자동 복구 동작은 이 시험에서 확인하지 않습니다. Linux Docker는
macOS를 부팅하지 않으며 ScreenCaptureKit, TCC 권한,
하드웨어 VideoToolbox, CGEvent 또는 실제 디스플레이 절전·분리 동작을 실행하지
않습니다. 그러므로 이 결과는 합성 소프트웨어 경로의 검증이고 Mac 실기기 판정을
대체하지 않습니다. 현재 Cloud executor에는 `/dev/kvm`, QEMU, macOS runtime이
없어 이 환경 안에서 Mac VM을 띄우는 방식도 사용할 수 없습니다.

#### 임시 가상 게이트 최신 재검증 (AD-026, 2026-12-07)

최신 `main` commit `406dddb7c5bf7e3766a355ad76c2b812dc9158af`에서 임시 개발 회귀
게이트를 다시 실행했습니다. Docker `golang:1.27-bookworm` 컨테이너에 승인된 CA bundle을
읽기 전용으로 연결해 `go mod download`, `go test -race ./...`, `go vet ./...`와
`aerodesk-engine`, `turn-fixture` 빌드를 실행했고 모두 통과했습니다. Cloud Linux executor에서
Playwright Chromium과 Docker로 만든 두 바이너리를 사용한 E2E도 두 경로 모두 통과했습니다.

- 직접 연결 `npm run test:e2e`: ICE 후보 `host/host`, 합성 640×360 영상 60프레임 디코딩.
- 테스트용 TURN 강제 경유 `E2E_TURN=1 npm run test:e2e`: ICE 후보 `relay/relay`, 61프레임 디코딩.
- 양쪽 경로에서 WebRTC 프레임 ID 상관, 보기 전용 기본값, 키보드·포인터·휠, 포커스 이탈 시
  입력 해제, 수동 연결 해제·재접속, 모바일 레이아웃과 JS 런타임 오류 부재를 확인했습니다.

이 결과는 현재 개발 변경의 가상 소프트웨어 회귀 게이트로 사용합니다. 합성 프레임은 Mac 화면이
아니며, 이 검증은 ScreenCaptureKit/TCC 권한, 실제 VideoToolbox 하드웨어 인코딩, CGEvent,
물리 디스플레이·잠자기, 자동 네트워크 장애 복구, 외부 네트워크 또는 RDP 성능을 확인하지
않습니다. 따라서 AD-026 게이트만 완료 처리하고 AD-001·AD-002·AD-004·AD-013·AD-005의
하드웨어·외부 검증 기준은 계속 미완료로 둡니다.

### AD-004 coturn TURN/UDP·TURN/TCP 가상 미디어 경로 (2026-12-11)

`npm run test:e2e:coturn`은 로컬 Docker의 `coturn/coturn:4.19.2-r0`를 host network로
실행하되 listener와 relay를 `127.0.0.1`에만 바인딩합니다. UDP 시험은 TURN listener를 열고
`transport=udp`를 사용하고 ICE relay-only 정책을 적용합니다. TCP 시험은 coturn의 UDP client listener를
끄고 `transport=tcp`를 사용하며 Chromium의 `disable_non_proxied_udp` 정책으로 peer 간 직접 UDP를
차단합니다. 양쪽 WebRTC peer는 두 경우 모두 TURN relay candidate만 사용합니다. Playwright ICE 통계에서 `relay/relay`,
각 요청과 일치하는 `relayProtocol=udp` 또는 `tcp`, TURN URL transport를 확인했습니다. coturn의
relay allocation 사이에서 전달되는 loopback UDP relay는 유지됩니다.

Cloud Linux Docker의 UDP·TCP 두 경로 검증은 coturn 경유 합성 1280×720 H.264 158–160프레임 decode, 합성 Opus audio,
keyboard/pointer/wheel/clipboard 입력, 두 video track, signaling 재접속 후 새 peer 영상 10프레임,
relay 프로세스 재시작 후 새 peer 영상 10프레임, 재접속 자격 증명 갱신과 계획된 TURN refresh 뒤
새 peer 영상 8프레임을 확인했습니다. 회귀 시나리오 전체가 통과했습니다. 최초 실행에서는
rootless Docker의 UID mapping으로 임시 coturn 설정 파일이 읽히지 않았고, private temp directory
안의 bind-mounted 설정을 coturn 프로세스가 읽도록 조정한 뒤 통과했습니다. E2E의 실패한 경로
assertion도 external coturn 실행에서 local Pion fixture 재시작을 건너뛰도록 고쳤습니다.

이는 같은 Linux host의 loopback TCP/UDP로 실행한 software-path 시험입니다. 실제 서로 다른
인터넷·NAT 환경, OS firewall 정책, TURN/TCP의 공인망 왕복, Mac 캡처·입력은 확인하지 않았습니다.
따라서 AD-004는 미완료입니다.

### AD-015 가상 signaling 복구·relay 재기동 (2026-12-07)

AD-015에서 자동 재접속으로 검증할 수 있는 범위를 Cloud Linux에서 시험했습니다. `npm --prefix
web test`의 backoff 단위 테스트 11/11, Docker `go test -race ./...` 및 `go vet ./...`가
통과했습니다. `scripts/e2e.mjs`는 다음 fault injection을 직접 연결·TURN 경유 각각 실행합니다.

1. 영상 연결 중 viewer WebSocket을 닫고 브라우저가 recovery 상태로 들어가 signaling에 다시
   인증하며 새 peer 연결을 협상하는지 확인합니다. host가 이전 peer를 해제하고 새 연결 상태로
   돌아오는 것도 확인합니다.
2. viewer를 수동 종료해 대기시킨 뒤 로컬 relay 프로세스를 종료·재시작합니다. host가 signaling에
   자동 재등록한 뒤 viewer를 수동 연결해 다시 영상을 받는지 확인합니다.
3. TURN 경유에서는 선택된 ICE 후보가 재연결 후에도 `relay/relay`인지, viewer가 받은 TURN
   사용자 이름의 SHA-256 fingerprint가 이전 세션과 다른지 비교합니다. 실제 자격 증명은 기록하지 않습니다.
4. 활성 TURN 영상 연결 중 로컬 Pion TURN fixture를 종료하고 같은 UDP 포트에서 재시작합니다.
   viewer의 자동 recovery, 새 peer의 영상 프레임, `relay/relay` 후보와 새 TURN 자격 증명 fingerprint를 확인합니다.

직접 경로는 `host/host`, TURN 경유는 `relay/relay` 후보였습니다. 최초 영상은 직접 경로 60프레임,
TURN 경로 61프레임을 디코딩했습니다. 자동 복구 뒤 새 peer의 inbound RTP 통계에서 5프레임,
relay 재기동 뒤 수동 재접속한 새 peer에서도 5프레임 이상 디코딩되는 것을 각각 확인했습니다.
이 시험은 클라이언트의 정상 WebSocket close, 같은 Cloud 안의 relay 재기동, 그리고
Pion 기반 로컬 TURN fixture 재기동 fault injection입니다. 실제 패킷 손실·인터페이스 전환·운영
coturn 장애 복구는 아니며, TURN 자격 증명 12시간 만료도 기다리지 않았습니다. 따라서 AD-015의
실제 네트워크 복구와 만료 전후 검증은 AD-004/AD-006 환경에서 남아 있습니다.

Cloud Linux 후속 검증 (2026-12-07)에서 직접 경로는 합성 영상 72프레임을 디코딩했고,
강제 TURN 경로는 두 번 실행해 각각 72·73프레임을 디코딩했습니다. 두 forced-TURN 실행 모두
TURN fixture 재기동 뒤 viewer가 recovery 상태를 지나 새 peer로 연결되고, 새 TURN credential
fingerprint와 `relay/relay` ICE 후보를 사용했으며, 새 peer에서 inbound RTP 영상 프레임 5개를
디코딩했습니다. `npm --prefix web test` 12/12, Docker `go test -race ./...`, `go vet ./...`,
engine·fixture 빌드도 통과했습니다. 컨테이너 안 Go 빌드는 Git VCS metadata 접근 문제 때문에
`-buildvcs=false`를 지정했습니다. 이 fault injection은 로컬 Pion fixture를 재시작한 시험이며,
운영 coturn, 실제 12시간 만료, 외부 네트워크 복구를 확인하지 않습니다.

GitHub Actions PR run [47816603168](https://github.com/zxcv859500/Aerodesk/actions/runs/47816603168)
은 최종 head `35a705ad4a00235adbbacc0c6210dfc0350be94e`에서 Linux, Windows, macOS job을 모두
통과했습니다. 세 플랫폼 검증은 Go·브라우저 테스트와 합성 영상의 직접/TURN 경로를 확인하며,
실제 Mac 캡처 권한·하드웨어 인코딩·외부 네트워크 시험의 증거로 사용하지 않습니다.

### AD-015 가상 TURN 자격 증명 갱신 (2026-12-10)

일반 browser room viewer는 TURN username의 Unix 만료 시각을 사용해 갱신을 예약합니다. 실제
transport의 `selectedCandidatePairId`가 가리키는 ICE 후보 쌍에 relay 후보가 있을 때만 만료 전
bounded reconnect를 시작합니다. 기존 초당 stats 수집이 route 변경을 확인해 direct 경로로 바뀌면
갱신 timer를 취소하고, relay 경로로 바뀌면 다시 예약합니다. timer callback도 실행 직전에 현재
peer와 선택 후보 경로를 재확인합니다. 기본 12시간 TTL에서는 5분 전에 재접속하고, 짧은 TTL에서는
남은 시간의 10%를 여유로 둡니다.
재접속은 기존 signaling recovery 경로를 사용해 새 ICE 설정과 TURN 자격 증명을 받아 peer를
재협상합니다. direct 후보와 STUN 전용 연결은 계획 재접속을 예약하지 않습니다.

Cloud Linux에서 `npm --prefix web test` 26/26, `go test -race
-gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' -buildvcs=false ./...`,
`go vet -buildvcs=false ./...`, engine 및 TURN fixture build, `node --check scripts/e2e.mjs`,
`git diff --check`가 통과했습니다. Go race suite는 Cloud overlay 공간이 부족해 GOCACHE·GOTMPDIR을
`/dev/shm`에 둔 Linux runner에서 실행했습니다. 리뷰 수정 뒤 합성 H.264 direct E2E는 `host/host`
후보로 157프레임, forced local TURN E2E는 `relay/relay` 후보로 152프레임을 디코딩했습니다. forced
TURN 시험에서 stale relay pair와 선택된 direct host pair를 함께 넣은 stats 응답을 만들어 예약된
callback을 실행했을 때 재접속하지 않고 peer 수와 연결 상태가 유지되는 것을 확인했습니다. 원래 stats를
복원한 뒤 갱신 callback을 가속 실행해 signaling 재접속, 새 TURN username fingerprint, 새 peer의 영상
10프레임 디코딩도 확인했습니다. 실제 네트워크 route 변경이나 12시간 경과를 기다린 시험은 아닙니다.

### AD-015 가속 TURN 갱신 timer (2026-12-11)

forced local TURN 합성 영상 시험에서 기본 12시간 자격 증명으로 예약된 production timeout을 가속했습니다.
테스트는 긴 timer를 취소한 다음 같은 production callback을 10ms native browser timeout으로 큐에 넣어
timeout event loop가 실행하게 하고, callback이 fired 상태를 남겼는지 확인합니다. callback 직접 호출은
사용하지 않습니다. 이후 signaling 재접속, 새 TURN username fingerprint, `relay/relay` ICE 후보, 새 peer
영상 10프레임 복구를 확인했습니다. 전체 forced TURN E2E는 합성 H.264 영상 156프레임을 디코딩했고,
Linux suspend recovery peer에서 영상 14프레임과 AudioContext RMS `0.1268`를 확인했습니다.

Cloud Linux 검증은 `node --check scripts/e2e.mjs`, `npm --prefix web test` (26/26), Go 1.27.4 engine 및
TURN fixture build, `TMPDIR=/dev/shm/aerodesk-e2e-tmp E2E_TURN=1 node scripts/e2e.mjs`로 실행했습니다.
가속한 것은 예약된 browser callback이며 서버 credential TTL과 현재 시각은 바꾸지 않았습니다. 따라서
이 시험은 실제 12시간 TURN 만료·만료 직전 relay 동작·외부 coturn 복구를 증명하지 않으며 AD-015는 미완료입니다.

이 기능은 일반 browser room viewer에 한정됩니다. paired native session의 서명된 authorization
만료 갱신은 다루지 않습니다. 합성 스트림·로컬 Pion TURN 검증은 운영 coturn, 외부 네트워크 전환,
실제 만료 시각에서의 연결 복구를 확인하지 않으므로 AD-015는 미완료입니다.

### AD-015 짧은 TTL 자동 갱신 (2026-12-11)

`AERODESK_TURN_CREDENTIAL_TTL`로 relay가 발급하는 TURN REST credential의 수명을 설정할 수 있게 했습니다.
기본값은 `12h`, 허용 범위는 `1m`–`24h`입니다. 기본 배포 설정과 Compose에도 기본값을 전달합니다.
짧은 만료 시각에서 브라우저가 실제 timeout event loop를 기다려 자동 갱신하는 경로를 검사합니다.

브라우저 E2E의 `E2E_TURN_CREDENTIAL_TTL` 입력은 timing assertion과 90초 timeout 상한이 맞도록 `1m`만
허용합니다. 예를 들어 `E2E_TURN=1 E2E_TURN_CREDENTIAL_TTL=2m node scripts/e2e.mjs`는 실제 E2E를 시작하기
전 명시적 오류로 거부됩니다. relay 환경 변수 자체는 기본 `12h`, `1m`–`24h` 범위를 지원합니다.

Pion loopback TURN fixture를 사용해 `TMPDIR=/dev/shm/aerodesk-e2e-tmp E2E_TURN=1
E2E_TURN_CREDENTIAL_TTL=1m node scripts/e2e.mjs`를 실행했습니다. 테스트는 one-minute TTL로 예약된 browser timer가
자연히 실행되는 것을 기다렸습니다. 자동 재인증 후 TURN username fingerprint가 바뀌고 새 peer 영상 10프레임과
`relay/relay` 후보를 확인했습니다. 반복 실행에서 전체 합성 영상 128프레임, Linux suspend 복구 peer 영상
14프레임, AudioContext RMS `0.1677`을 기록했습니다.

Docker daemon의 VFS 저장공간 부족으로 저장소의 coturn 4.19.2 컨테이너 E2E는 컨테이너 생성 전에 실패했습니다.
대신 Debian 13의 coturn 4.6.1 package와 필요한 shared library를 `/dev/shm`에 임시로 풀어 loopback-only UDP
TURN 서버를 띄우고 같은 E2E를 실행했습니다:

```sh
TMPDIR=/dev/shm/aerodesk-e2e-tmp \
  E2E_TURN=1 \
  E2E_TURN_URL='turn:127.0.0.1:49300?transport=udp' \
  E2E_TURN_SECRET='<ephemeral 64-hex test secret>' \
  E2E_TURN_CREDENTIAL_TTL=1m \
  node scripts/e2e.mjs
```

Coturn 시험에서 actual TURN REST HMAC 자격 증명으로 `relay/relay`, `relayProtocol=udp`, 갱신 후 새 peer 영상
10프레임, 전체 합성 영상 127프레임을 확인했습니다. 별도 `turnutils_uclient` 요청에서 HMAC이 맞지만 username
timestamp가 한 시간 지난 credential은 allocation이 거부됐습니다. 이 수동 서버는 Coturn 4.19.2 container
경로를 대체하지 않습니다. Coturn 프로세스 자체의 restart는 이 run에서 시험하지 않았습니다.

이외에 `go test -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' -buildvcs=false ./cmd/aerodesk-engine ./internal/relay`,
`go vet -buildvcs=false ./cmd/aerodesk-engine ./internal/relay`, Go engine·TURN fixture build, Compose 설정 파싱,
`node --check scripts/e2e.mjs`, `npm --prefix web test` (26/26), `git diff --check`가 통과했습니다.
따라서 짧은 TTL browser renewal과 loopback Coturn의 유효·만료 REST credential 동작은 가상 검증했지만,
고정 이미지 Coturn 4.19.2 전체 harness, 운영 12h 만료, 외부망 전환 및 paired native session은 확인하지
않았으므로 AD-015는 미완료입니다.

### AD-015 paired native session authorization 만료 (2026-12-11)

Go 1.27.4 Linux runner의 directory 통합 시험은 승인된 pairing으로 session challenge를 만들고 host가
서명해 승인한 뒤, host/viewer audience별 grant가 같은 1시간 만료 시각을 갖는지 확인합니다. 가짜 시계를
만료 시각으로 옮기면 두 grant의 서명 검증이 모두 실패하고 directory가 저장된 challenge·nonce·grant를
지우며, relay gate가 session을 비활성화하고 host가 busy 상태에서 풀리는지 검사합니다. 만료 session의
status 조회는 404이며 authorization을 돌려주지 않습니다. 새 challenge는 새 session ID를 발급하고, 그 ID로
보낸 새 session request가 host의 pending 목록에 나타납니다. 새 요청은 자동 승인되지 않고 host 승인을 기다립니다.

Relay 통합 시험은 5초짜리 동일 session grant로 host와 viewer를 모두 연결하고 만료 timer가 두 WebSocket을
닫은 뒤 native room을 제거하는지 확인합니다. 기존 Cloud Docker Go 1.27.4 runner에서 아래 검증을 통과했습니다.
Docker VFS 저장공간이 가득 차 새 컨테이너를 만들 수 없어 변경된 두 test file을 Go overlay로 전달하고
`TMPDIR=/dev`를 사용했습니다. runner의 `internal/directory`·`internal/relay` production sources는 작업 기준
commit과 동일합니다. 이는 로컬 검증이며 GitHub status check가 아닙니다.

```sh
go test -race -buildvcs=false -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./internal/directory ./internal/relay
go test -race -buildvcs=false -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' -run '^TestNativeSessionAuthorizationExpiryClosesPairedRelayPeers$' -count=3 ./internal/relay
go vet -buildvcs=false -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./internal/directory ./internal/relay
```

이들은 서명·directory·relay lifecycle을 가상 시계와 짧은 만료 timer로 검사합니다. 실제 1시간 경과,
Windows/macOS native UI의 만료 표시와 새 host 승인 흐름, 외부 network 또는 배포 relay는 확인하지 않습니다.
자동 grant 갱신이나 host 재승인 정책 변경을 뜻하지 않으므로 AD-015는 계속 미완료입니다.

### AD-006 Cloud signaling 중단 시 입력 해제 (2026-12-07)

Cloud Linux의 `scripts/e2e.mjs`에서 연결을 수동 복구한 뒤 제어 모드를 켜고 `KeyB` keydown을
host가 받는 것을 확인했습니다. keyup 전 viewer의 signaling WebSocket을 닫고, 시험용 telemetry ID로
viewer가 열린 data channel에서 보낸 명시적 `release`와 host teardown이 생성한 `release`를 구분했습니다.
직접 `host/host` 및 강제 TURN `relay/relay` 양쪽에서 viewer의 명시적 release는 host의 peer teardown
전에 도착하지 않았습니다. host가 peer를 닫으며 별도로 내보낸 untagged `release`는 관찰됐고,
viewer는 자동 재인증·새 peer 영상 및 제어 해제를 마쳤습니다. 직접 `npm run test:e2e`는 70개,
강제 TURN `E2E_TURN=1 npm run test:e2e`는 72개의 합성 640×360 프레임을 디코딩했습니다.
두 경로 모두 재접속한 peer의 영상 복구 프레임 5개를 받았고, `npm --prefix web test` 12/12가
통과했습니다.

이는 로컬 signaling 종료 fault injection과 synthetic video입니다. host peer teardown이 프로토콜 수준
`release`를 발생시키는 것만 확인하며, viewer의 명시적 release 메시지가 종료 경합에서 전달되지는
않았습니다. macOS native `CGEvent`가 실제 눌린 OS 키를 해제하는지, 물리 입력 장치, 실제 네트워크
전환, 장시간 자원 누적, 12시간 TURN 자격 증명 만료, 시스템 잠자기·화면 분리는 검증하지 않습니다.
AD-006은 외부 환경 시험을 대기합니다.

#### 활성 viewer 연결 중 로컬 relay 재시작

viewer가 연결된 상태에서 signaling relay 프로세스를 종료하고 같은 포트로 재기동했습니다.
브라우저가 WebSocket 종료를 감지해 recovery 상태에 들어간 뒤 자동 재인증했고, Go host도
재기동된 relay에 다시 인증했습니다. 새 PeerConnection이 연결된 후 새 peer의 합성 영상 프레임
5개를 확인했습니다. 두 실행 모두 direct 경로는 `host/host`, forced TURN은 `relay/relay` 후보였습니다.
총 디코딩은 첫 실행에서 direct 67·TURN 70프레임, 반복 실행에서 direct 70·TURN 75프레임이었고,
두 TURN 실행 모두 credential fingerprint가 재시작 후 변경됐습니다. `relayRestartFrames` 및
`turnRestartFrames`는 새 peer에서 확인한 복구 프레임 수입니다.

이는 같은 Cloud 환경의 signaling relay 프로세스 fault injection입니다. 운영 서버 재시작,
실제 네트워크 변경·패킷 손실, 장시간 자원 누적, 12시간 TURN 만료, macOS native 입력·잠자기
동작은 검증하지 않습니다.

### AD-006 Linux relay lifecycle and resource soak (2026-12-11)

Linux 전용 `internal/relay/relay_soak_linux_test.go`는 32회 사전 실행 뒤 host/viewer signaling 세션
1,000회를 측정합니다. 매 회차 합성 offer/answer 메시지를 전달하고 host와 viewer 중 먼저 종료할 쪽을
번갈아 바꿉니다. 고유 session ID, `peer-left` 또는 host-first 종료 시 viewer 종료, 종료 후 빈
peer/room/pending 상태를 확인합니다. 변경하지 않은 기본 60회 burst 제한을 넘지 않도록 64개의 loopback
IPv4 출발지 주소를 사용합니다.

사전 실행 뒤와 측정 종료 뒤에 `/proc/self/fd`, `runtime.NumGoroutine`, GC 후
`runtime.MemStats.HeapAlloc`을 기록합니다. 종료 시 기준선보다 파일 디스크립터는 +2, goroutine은 +4,
live heap은 +16 MiB 이내여야 합니다. 첫 계측에서 테스트 보조 코드의 자원 보유를 발견했습니다.
연결별 `t.Cleanup` closure가 이미 닫은 클라이언트 참조를 테스트 종료까지 보관했고, host-first 경로는
viewer 쪽 로컬 소켓을 닫지 않았습니다. 수정 뒤 각 회차 안에서 두 클라이언트를 닫고 cleanup closure를
남기지 않습니다.

로컬 Docker runner의 Go 1.27.4에서 targeted race 시험 3회, 전체 Go race suite와 `go vet`이 통과했습니다.

```sh
go test -buildvcs=false -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./internal/relay -run '^TestRelayHostViewerLifecycleSoak$' -count=3
go test -buildvcs=false -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./...
go vet -buildvcs=false ./...
```

이 검사는 Linux relay signaling churn과 프로세스의 파일 디스크립터·goroutine·live Go heap을 측정합니다.
12시간 RSS 변화, 미디어/입력, 프로세스 재시작, 실제 네트워크 인터페이스 전환, TURN 자격 증명 만료,
macOS 잠자기/잠금/화면 분리 또는 배포된 relay는 확인하지 않습니다. 이 항목들은 가상 시험 범위 밖에
남아 있으므로 AD-006은 계속 열어 둡니다.

### AD-006 짧은 TTL 반복 TURN 갱신 soak (2026-12-11)

Cloud Linux `scripts/e2e.mjs`에 `E2E_TURN_RENEWAL_CYCLES`를 추가했습니다. 1–12의 값만 허용하며,
`E2E_TURN_CREDENTIAL_TTL=1m` forced-TURN 시험에만 적용됩니다. 각 cycle에서 E2E는 예약된 timer를
압축하거나 호출하지 않고 실제 browser timeout event를 기다리고, 관측 대기 시간이 예약값보다 2초 이상
짧아지지 않았는지 확인합니다. 이어 새 signaling 인증·TURN username fingerprint·relay peer, 새 peer의
영상 10프레임 이상, 이전 peer의 `connectionState=closed`를 확인합니다.

첫 독립 리뷰에서 일반 연결의 45초 timeout이 renewal timer로 오인될 수 있다는 점을 찾아냈습니다.
E2E는 이제 `ready` 응답에 있는 TURN username 만료 시각으로 production renewal delay를 다시 계산하고,
그 값과 일치하는 50–60초 timer만 잡습니다. 취소된 timer capture는 지우며, 각 실행에 고유 token을 붙여
현재 peer·유효한 자격 증명·해당 token의 callback 실행이 한 cycle에 속하는지 확인합니다. Token 발화 뒤
생성된 replacement peer를 token과 peer index로 기록하고, 이전 peer가 닫힌 뒤 해당 새 peer가 연결됨을 확인합니다.

Pion loopback TURN 시험 명령:

```sh
TMPDIR=/dev/shm/aerodesk-e2e-tmp \
  E2E_TURN=1 \
  E2E_TURN_CREDENTIAL_TTL=1m \
  E2E_TURN_RENEWAL_CYCLES=12 \
  node scripts/e2e.mjs
```

12 cycle 모두 통과했습니다. 각 credential의 browser timer 예약은 약 53–54초였고, 실제 대기는 약 52–54초로
예약값보다 2초 이상 짧아지지 않았습니다. 각 token으로 생성된 replacement peer에서 영상 10프레임 이상을
디코딩했습니다. 합성 H.264 전체 127프레임이 디코딩됐습니다.

같은 E2E를 loopback-only Debian Coturn 4.6.1 UDP server에 연결해 반복했습니다. 임시 `coturn` package와
runtime libraries를 `/dev/shm`에 풀어 실행했으며, server URL은 `turn:127.0.0.1:49300?transport=udp`였습니다.
12 cycle 모두 `relay/relay`와 `relayProtocol=udp`에서 통과했고 각 새 credential로 TURN allocation·영상 10프레임 이상을
확인했습니다. 전체 합성 영상은 129프레임을 디코딩했습니다. 저장소가 사용하는 Coturn 4.19.2 Docker harness는
VFS 저장공간이 없어 실행되지 않았으므로, 이번 수동 검증이 해당 이미지의 동작을 대체하지 않습니다.

이 약 11분짜리 반복 시험은 계획된 TURN 재인증과 peer 교체를 스트레스합니다. 실제 12시간 사용·RSS 누적,
만료 시각까지의 장기 운영, coturn 4.19.2 container, 운영 외부망, macOS native sleep/lock/display는 검증하지
않았으므로 AD-006은 계속 미완료입니다.

### AD-009 로컬 TURN/TLS 구성 (2026-12-07)

`./scripts/test-turn-tls.sh`와 `AERODESK_TEST_TURN_TLS_PORT=443 ./scripts/test-turn-tls.sh`가
각각 5349/TCP와 443/TCP에서 외부 네트워크를 제거한 Docker `--network none`의
`coturn/coturn:4.19.2-r0`를 사용해 저장소의
`deploy/turn-entrypoint.sh`를 실행했습니다. 컨테이너 안에서 만든 임시 인증서에 대해
호스트 이름과 신뢰 검증이 성공했고, `turnutils_uclient`로 TURN REST HMAC 인증 할당과
TLS를 통한 IPv4 peer permission을 확인했습니다. Peer 주소는 RFC 5737 TEST-NET-1의
`192.0.2.1`이며 응답을 기대하지 않습니다.

첫 실행은 두 구성을 고쳤습니다. 인증서 경로에 `/`가 포함될 때 기존 `sed` 치환식이 실패해
TLS server가 시작되지 않았고, `denied-peer-ip=::`는 Coturn 4.19.2에서 IPv4 peer까지
거부해 403을 반환했습니다. 진단 중 `1.1.1.1`에서 이를 재현했고, 자동 검증은 예약 주소인
TEST-NET-1 `192.0.2.1`만 사용합니다. 설정 생성은 `printf`로 바꾸고 광역 deny 규칙을 제거한 뒤
TLS handshake, allocation, peer permission 검사를 다시 통과했습니다.

이 두 가상 실행은 컨테이너 loopback의 5349/TCP와 443/TCP listener, TLS, 인증 및 allocation을
확인합니다. Linux CI에서 두 포트 모두 반복합니다. `--network none` 시험이므로 공인 도메인 인증서,
외부 443/TCP 도달성, L4 분기, 실제 제한망 정책, 인증서 자동 갱신과 외부 peer의 영상 왕복은
검증하지 않았습니다. AD-009는 미완료이며 실제 제한망·인증서 운영 확인이 남습니다.

### AD-009 격리된 Docker 클라이언트 검증 (2026-12-11)

`scripts/test-turn-tls.sh`를 개선해 coturn 서버와 TURN 클라이언트를 서로 다른 컨테이너로
실행하고, 외부 경로가 차단된 Docker 내부 bridge에서 통신하도록 했습니다. 자체 서명 인증서의
TLS 체인과 `turn-test` 호스트 이름, TURN REST HMAC 할당, 만료 자격 증명 거부, RFC 5737
TEST-NET-1 IPv4 peer permission을 기본 5349/TCP와 443/TCP에서 모두 확인했습니다. 두 포트
시험과 `bash -n scripts/test-turn-tls.sh`가 통과했습니다.

이는 컨테이너 사이의 가상 연결이며 공인 서버 접근성, 443 이외 포트를 실제로 차단하는 기업
방화벽, L4 라우팅, 공인 인증서 자동 갱신, 외부 peer 왕복은 검증하지 않습니다. 따라서 AD-009는
미완료로 둡니다.

### AD-009 TURN/TLS 합성 미디어 경로 (2026-12-11)

`npm run test:e2e:coturn-tls`는 coturn 4.19.2를 loopback 전용으로 실행하고 TCP 443 TLS listener와
UDP relay 포트를 `127.0.0.1`에 바인딩합니다. 스크립트는 임시 self-signed 인증서를 만들고 IP SAN과
인증서 체인을 OpenSSL로 검사합니다. Go 피어가 사용하는 임시 신뢰 bundle과 Chromium에 전달하는
SPKI allowlist는 이 시험 안에서만 유효합니다. `.github/workflows/ci.yml`의 Linux job에서도 같은
명령을 실행하도록 추가했습니다.

Playwright Chromium에서 direct UDP를 차단하고 `turns:127.0.0.1:443?transport=tcp`를 사용했습니다.
선택된 ICE 후보가 `relay/relay`, `relayProtocol=tls`인지 확인하고, 합성 1280×720 H.264 159프레임과
Opus audio, keyboard/pointer/wheel/clipboard, signaling 복구, relay 재시작 뒤 영상 복구,
TURN credential 재발급·갱신을 검사했습니다. 실행 결과는 모두 통과했습니다.

이 시험은 loopback과 자체 서명 인증서만 사용합니다. 공인 인증서·도메인, 실제 외부망에서 TCP 443
도달성, NAT·방화벽·L4 분기, 외부 peer 및 Mac 화면 캡처/OS 입력은 검증하지 않았으므로 AD-009는
미완료입니다.

### AD-010 브라우저 PC 목록 저장 경계 (2026-12-07)

`scripts/e2e.mjs`가 로컬 viewer에서 수동 room/token, session-link 입력, URL hash 세 경로로
PC 항목을 추가합니다. localStorage, sessionStorage, IndexedDB, Cache Storage와 cookie jar에
데이터가 없는지 확인합니다. 저장 대화상자를 닫으면 credential 입력란이 비고, hash와
브라우저 history에 session credential이 남지 않으며, 페이지 새로고침 뒤 메모리의 PC 항목이
사라집니다. 이 Playwright 검사는
현재 브라우저 viewer의 탭 한정 동작을 확인하며 OS Keychain/Credential Manager, persistent
native PC 목록, 장치 pairing이나 다른 기기와의 동기화를 확인하지 않습니다.

Cloud Linux에서 `npm run test:e2e`와 `E2E_TURN=1 npm run test:e2e`를 각각 실행해
이 저장 경계 검사를 통과했습니다. 직접 경로와 강제 TURN 경로에서 합성 640×360 영상
각각 62프레임과 60프레임을 디코딩했습니다. 실제 Mac 화면 캡처나 OS 보안 저장소는
사용하지 않았습니다.

### AD-027 디렉터리 API 가상 검증 (2026-12-08)

Linux Docker의 Go 1.27에서 `go test -race ./...`, `go vet ./...`, engine/fixture 빌드를
실행했습니다. 디렉터리 통합 테스트는 `-race -count=20`으로 반복했습니다. 영속 디렉터리
생성·재시작, host/client Ed25519 proof, host 초대 서명 확인,
명시적 승인·취소, 취소 상태 재시작 보존, 1회 코드 재사용 거부, 만료 코드 거부,
동시 redemption 중 한 번만 성공하는 불변식, 잘못된 서명 거부, heartbeat의 stale replay
거부와 90초 이후 offline 계산을 검사합니다. 디렉터리 파일에 private key나 host bearer key가
없고 POSIX 파일 mode가 `0600`인지도 확인합니다. 브라우저 단위 16/16, 새 바이너리의 direct
E2E 90프레임과 forced-TURN E2E 91프레임도 통과했습니다.

추가 컨테이너 smoke test는 static Go 바이너리를 read-only/nonroot distroless 컨테이너에서
기동해 `/healthz`, `AERODESK_DIRECTORY_PATH` 경로의 signed host bootstrap route와
서명된 device-list 조회를 확인했습니다. host 공개키를 등록한 뒤 컨테이너를 재시작하고
같은 키로 조회해 named volume의 데이터가 유지되는 것을 확인했습니다. Docker volume에서
data directory는 `0700`, state file은 `0600`이며
소유자는 `65532:65532`였습니다. 이때 volume 디렉터리가 `0755`로 생성되는 구성을 발견해
Dockerfile `COPY --chmod=0700`을 적용하고 다시 확인했습니다. `docker compose config --quiet`도
통과했습니다.

PR #82의 첫 독립 리뷰에서 발견된 세 가지 항목을 수정했습니다. 초대 생성은 저장소 mutex를
얻은 뒤 만료를 다시 확인합니다. host 1,024개, invite 4,096개, 전체 pairing 4,096개·host별
256개, replay ID 16,384개의 상한을 두고, 30일 지난 pending/revoked pairing과 180일 동안
pair가 없는 비활성 host를 다음 변경 때 정리합니다. 승인된 pairing은 자동 삭제하지 않습니다.
일반 요청의 replay 용량 중 4,096개를 revoke에 예약해 일반 변경이 503으로 거부되는 상황에서도
취소가 가능하도록 했습니다. 상태 파일 교체 뒤 POSIX 상위 디렉터리를 동기화하고, Windows는
`MoveFileExW(MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH)`를 사용합니다.

같은 리뷰어의 2차 재리뷰에서 host 간 용량 격리도 필요하다고 확인했습니다. 따라서 초대는
전체 4,096개·host별 128개, replay ID는 전체 16,384개·host별 1,024개로 제한하고, 일반
replay 요청은 전체 12,288개·host별 768개까지만 사용합니다. 남은 전체 4,096개·host별 256개
공간은 해당 host의 pairing 취소에 예약합니다. 이로써 한 host의 초대 생성이나 heartbeat가
다른 host의 quota를 소진하지 못하게 합니다.

이전 버전 상태에는 replay ID의 host owner map이 없을 수 있습니다. 마이그레이션은 ID를
버리지 않아 재생 방지를 유지하며, owner 없는 ID를 일반 요청의 공용 host quota에 보수적으로
포함합니다. 이 임시 제한은 해당 10분 TTL 동안 일반 쓰기를 HTTP 503으로 막을 수 있지만,
취소 전용 예약 용량에는 포함되지 않습니다. 기존 quota보다 pairing이 많은 상태도 읽고 취소할
수 있으며, 신규 pairing은 정해진 상한을 넘겨 추가되지 않습니다.

첫 수정 head의 추가 가상 검증에서 초대가 mutex 대기 중 만료되는 경로, 전역 host·invite·
pairing·replay 용량, 예약된 취소 용량과 만료 기록 정리를 단위/통합 테스트로 확인했습니다.
Docker Go 1.27의 `go test -race ./...`, `go vet ./...`, engine/TURN fixture 정적 빌드와
directory race 테스트 20회 반복이 통과했습니다. Windows amd64와 macOS arm64용 directory
테스트 바이너리도 Linux에서 교차 컴파일했습니다. 브라우저 테스트 16/16, direct E2E
96프레임, forced-TURN E2E 95프레임, 임시 검증값을 사용한
`docker compose config --quiet`가 통과했습니다. 교차 컴파일은 대상 OS의 실행 검증이 아닙니다.

2차 재리뷰 후 host별 invite/replay quota와 quota 격리 통합 테스트를 추가했습니다. 현재 수정
코드에서 Docker Go 1.27 `go test -race ./...`, `go vet ./...`, engine/TURN fixture 빌드,
directory race 테스트 20회, Windows amd64/macOS arm64 directory 테스트 교차 컴파일이
통과했습니다. 브라우저 테스트 16/16, direct E2E 92프레임, forced-TURN E2E 93프레임,
`docker compose config --quiet`도 통과했습니다.

per-host quota 적용 전 head `36fd73553f4cd5cce35d12e3b79434d763a71fe8`의 Actions run
[47975538643](https://github.com/zxcv859500/Aerodesk/actions/runs/47975538643)과 per-host quota
head `912f8cdbbc115cf5451943f25de3cd7ef8576370`의 run
[47979181716](https://github.com/zxcv859500/Aerodesk/actions/runs/47979181716)은 Linux·Windows·macOS
job 모두 성공했습니다. 각 run은 해당 head의 OS별 파일 교체 경로를 실행했습니다.

3차 리뷰에서 발견된 레거시 상태 문제를 보완했습니다. host별 승인 pairing 상한보다 많은
구버전 JSON을 열고 유효한 host signature로 pairing을 취소한 뒤, 저장 파일을 다시 열어
취소 상태가 유지되는지 테스트합니다. owner map이 없는 replay ID는 재생 방지를 위해 유지하고
일반 host quota에 공용 사용량으로 계산하며, 취소 reserve 계산에서는 제외하는 경계를 테스트합니다.
Docker Go 1.27에서 `go test -race ./...`, `go vet ./...`, `go test -race -count=20
./internal/directory`가 통과했습니다. Windows amd64와 macOS arm64 directory 테스트 바이너리도
Linux에서 교차 컴파일했습니다. 이 결과는 PR #82 head
`01adb7c4070e8c8194f0b4a1206cc6b9417b72ac`의 로컬 변경에 해당합니다. 같은 head의 Actions run
[47982443646](https://github.com/zxcv859500/Aerodesk/actions/runs/47982443646)은 Linux·Windows·macOS
job 모두 성공했습니다. 이 head의 독립 재리뷰는 코드 문제 없이 문서의 Actions 대기 표기만
지적했습니다([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505397246)).
그 뒤 문서 head `b5f5e73ceb43329c19fc848db137fb850566e94a`의 Actions run
[47983427374](https://github.com/zxcv859500/Aerodesk/actions/runs/47983427374)도 Linux·Windows·macOS
모두 통과했습니다. 이 run은 구현 head의 [47982443646](https://github.com/zxcv859500/Aerodesk/actions/runs/47982443646)과
별개이며, 최신 문서 head의 검증 결과로 기록합니다. 같은 리뷰어가 문서 head에 run 기록이 없다고
추가 지적해([재리뷰](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505513823),
[상태 보정](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505525008)) 이 기록을 보완했습니다.
후속 문서 head `09668740c9ebdbb16961808d79c2ca635c2355f3`의 Actions run
[47984332226](https://github.com/zxcv859500/Aerodesk/actions/runs/47984332226)도 Linux·Windows·macOS
모두 통과했습니다. 최종 독립 재리뷰에서 이전 migration 항목과 문서를 다시 확인해 추가 발견 사항이
없음을 확인했습니다([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505590077)).
PR #82는 이 head에서 squash merge commit `a5df8c251c8c4751a9dcfbd33af46fa3b8dcb5ab`로 병합됐고,
병합 뒤 `origin/main`에서 해당 SHA를 확인했습니다. 이 근거는 AD-027의 서버 디렉터리 단계를
마무리하며, native UI·OS credential store·native session 연결과 실제 장치 검증은 남아 있습니다.

이는 단일 relay 프로세스의 Go API·파일 저장 가상 검증입니다. native UI, macOS Keychain,
Windows CNG/자격 증명 저장소, 두 실제 장치 간 pairing, 세션 signaling에 pair 권한 연결,
다중 relay replica, 운영 외부망은 이 시험 범위에 포함되지 않습니다.

### AD-030 macOS Keychain client identity 가상 검증 (2026-12-08)

PR #83 head `38ecd179fd353a532fa759c1b6b1714f6547d646`의 macOS 15 Actions runner에서
`swift test --package-path macos`가 통과했습니다. 격리된 Keychain service 이름으로 Ed25519
identity 생성·재조회, 안정적인 공개키와 directory 호환 `SHA-256(publicKey)` `deviceID`,
재조회 identity의 서명 검증과 다른 메시지 서명 거부, 삭제·멱등 삭제·새 identity 생성 및
identity가 없을 때 조회만으로 생성하지 않는 동작을 검사했습니다. 같은 run
[47986676583](https://github.com/zxcv859500/Aerodesk/actions/runs/47986676583)에서 Linux·Windows·macOS
job이 모두 통과했고, macOS job의 Apple Silicon 앱 빌드 및 합성 direct/TURN 경로도 통과했습니다.

독립 리뷰는 PR #83의 해당 head에서 실행 가능한 발견 사항이 없다고 확인했습니다
([리뷰 코멘트](https://github.com/zxcv859500/Aerodesk/pull/83#issuecomment-7505981365)). PR #83은
최신 head를 지정해 squash merge `e1bbeaac24cf5fcbde3754859b884363062ad065`로 병합됐고,
병합 후 `origin/main`에서 같은 SHA를 확인했습니다.

이는 실제 macOS Keychain API를 사용하는 가상 runner 검증입니다. 앱 프로세스 재시작을 별도
실행하지 않았고, 실제 host/client pairing, native PC 목록·승인 UI, session transport,
Windows Credential Manager/CNG, Keychain backup/restore, hardware-backed storage 및 실기기 동작은
검증하지 않았습니다. AD-027은 전체 범위에서 계속 미완료입니다.

### AD-031 Windows Credential Manager client identity 가상 검증 (2026-12-08)

PR #84 head `65fde3dbb957172dc8fbf7fd757a9edd0cea89f2`의 `windows-latest` runner에서
`go test -race ./...`가 통과했습니다. Windows 테스트는 실제 Credential Manager generic
credential 생성·조회·삭제와 local-machine persistence 속성, 새 프로세스에서 같은 identity를
읽는 동작, 여섯 프로세스의 동시 첫 실행이 하나의 identity를 공유하는 동작을 확인했습니다.
공통 Go identity의 RFC 8032 Ed25519 형식 및 directory 호환 `SHA-256(publicKey)` device ID도
테스트했습니다. 전체 Actions run [47991111832](https://github.com/zxcv859500/Aerodesk/actions/runs/47991111832)의
Linux·Windows·macOS job이 모두 성공했습니다.

독립 리뷰는 해당 PR head에서 실행 가능한 발견 사항이 없다고 확인했습니다
([PR 대화의 리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/84#issuecomment-7506656597));
미해결 리뷰 스레드는 없었습니다. PR #84는 squash merge `92cb1c05941ce718faab1edddb877c26c96a3b31`로
병합됐고, 병합 상태 및 해당 SHA의 `origin/main` 포함을 확인했습니다.

이는 Windows hosted runner의 사용자 Credential Manager API를 이용한 가상 검증입니다. 앱 UI와
credential lifecycle 연결, PC 목록·pairing, 세션 transport, Windows profile 이동·backup,
두 실기기 간 연결은 확인하지 않았습니다. 로컬 Windows 바이너리 교차 컴파일은 실제 Windows
실행 근거가 아닙니다. AD-027 전체는 계속 미완료입니다.

### AD-032 macOS Keychain client identity 프로세스 지속성 가상 검증 (2026-12-08)

PR #85 최초 head `ebe141cf53d55c45db03667f9b1a5d00ec29a61f`의 macOS 15 runner에서
`swift test --package-path macos`와 Apple Silicon 앱 빌드가 통과했습니다. 새 테스트는 실제
`ClientDeviceIdentity.swift`를 격리된 임시 helper 실행 파일에 포함해 컴파일한 뒤, 첫 프로세스가
Keychain identity를 생성하고 종료하고 두 번째 프로세스가 같은 저장소에서 다시 읽도록 합니다.
두 실행에서 Ed25519 공개키와 `deviceID`가 일치했고 seed는 출력하지 않았습니다. 최초 버전은
테스트 항목 삭제 오류를 검사하지 않아 아래 독립 리뷰에서 수정 사항이 발견됐습니다.

첫 리뷰는 cleanup 결과를 무시할 수 있는 P2를 발견했습니다
([리뷰 코멘트](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507193955)).
테스트를 helper의 삭제 종료 코드와 새 프로세스의 항목 부재를 검사하도록 수정했습니다. 수정 head
`bed8efb17bcbd22ec23c29805a8c4b273121b7fb`의 전체 Actions run
[47995693594](https://github.com/zxcv859500/Aerodesk/actions/runs/47995693594)에서 Linux·Windows·macOS
job이 모두 성공했고 macOS Keychain 테스트, 앱 빌드와 합성 direct/TURN 경로도 통과했습니다.
같은 리뷰어는 재리뷰 시점에 TODO의 pending 문구가 오래됐다는 P3를 지적했고, 그 문구를 보정했습니다
([재리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507323418)).
최종 문서 head `b8cfcceedbf233f5bc31890ef345cea4704b64b9`의 Actions run
[47996458289](https://github.com/zxcv859500/Aerodesk/actions/runs/47996458289)에서 Linux·Windows·macOS
세 job이 모두 성공했습니다. 같은 head의 최종 독립 리뷰에서 실행 가능한 발견 사항이 없음을 확인했습니다
([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507392130)). PR #85는
squash merge commit `8dbbb9fd20101672ad27fb4a30cc716a04ec8cd5`로 병합됐고, GitHub의 Merged 상태와
같은 SHA의 `origin/main` 포함을 확인했습니다.
이 검증은 hosted macOS의 실제 Keychain API를 사용하지만, AeroDesk 앱 자체를 종료·재시작하거나
pairing/session UI를 연결하지 않습니다. Keychain backup/restore, hardware-backed 저장, 실제 Mac
기기 동작도 검증 범위 밖입니다. AD-027 전체는 계속 미완료입니다.

### AD-027 native pairing management feature 가상 검증 (2026-12-08)

`internal/directoryclient`는 in-process `directory.Service`를 `httptest`로 호출하는 host/client
통합 시험을 추가했습니다. 시험은 bootstrap, 일회 초대 생성·redeem, host 초대 서명과 공개키/ID
검증, pending·approved·revoked 상태 조회, device 목록, presence heartbeat를 확인합니다. 추가로
잘못된 client 서명, 만료 초대, replay된 동일 서명 요청, remote HTTP error body 비노출,
redirect 미추적, 변조된 host invitation transcript 거부와 endpoint scheme 제한을 검사합니다. TLS
httptest 서버의 `/api/directory` mount를 통해 bootstrap/presence를 호출하고 bootstrap bearer가
등록 endpoint에만 전송되는지도 확인합니다.

Linux Docker Go 1.27.4에서 아래 전체 race suite, `go vet -buildvcs=false ./...`, engine/client/TURN
fixture 빌드, directory client·paired-device store·CLI race 테스트 20회 반복을 통과했습니다.

```sh
go test -race -buildvcs=false ./...
go vet -buildvcs=false ./...
go test -race -count=20 -buildvcs=false ./internal/directoryclient ./internal/devicelist ./cmd/aerodesk-client
go build -buildvcs=false -o /tmp/aerodesk-engine ./cmd/aerodesk-engine
go build -buildvcs=false -o /tmp/aerodesk-client ./cmd/aerodesk-client
go build -buildvcs=false -o /tmp/turn-fixture ./scripts/turn-fixture
npm --prefix web test
```

Windows amd64와 macOS arm64에서 `directoryclient`, `devicelist`, `aerodesk-client` test binary
교차 컴파일이 통과했습니다. 로컬 검증은 Go pairing API·CLI·파일 저장 경로와 기존 브라우저 단위
테스트(16/16)를 확인합니다. SwiftUI 화면, macOS Keychain에 연결된 앱 흐름, Windows Credential
Manager를 호출하는 CLI 실행은 이 Linux 환경에서 실행하지 않았습니다. 해당 소스는 push 후
hosted macOS/Windows CI에서 검증해야 합니다. 두 실제 OS 기기 간 pairing·승인·취소와 외부망 연결,
native session signaling/media도 확인하지 않았습니다. AD-027 전체는 미완료입니다.

### AD-027 feature PR review follow-up (2026-12-08)

Independent review of PR #86 head `6247bb5efc9bc159a5ac507fbf1477cfba123613` found that a lost redeem response
could consume the one-time code without leaving the client a recovery path, and that leaving the macOS device page
canceled host presence heartbeats while the app stayed open. The same head's macOS CI run
[48008395264](https://github.com/zxcv859500/Aerodesk/actions/runs/48008395264) passed Linux and Windows, but the
Swift test target did not compile because its request handler omitted explicit `self` references.
After that test compile fix, run
[48012226631](https://github.com/zxcv859500/Aerodesk/actions/runs/48012226631) passed Linux and Windows but the
macOS Swift compile failed because `DirectoryClient.heartbeat()` returns `Date`, while `PairingManager` treated it
as a presence object. The current feature diff now records a successful heartbeat as online.
The next run [48012809040](https://github.com/zxcv859500/Aerodesk/actions/runs/48012809040) passed the Linux and
Windows jobs and compiled the macOS app, but its Swift API tests returned HTTP 400 from the URLProtocol mock, which
only decoded `httpBody` and did not read a streamed body; the host transition test also supplied a bootstrap key
shorter than the required 32 bytes. The current test diff reads either body representation and uses a valid key.

The feature diff now derives a stable redeem request ID from the code and client ID, stores the original public
redemption response with the pairing in directory state v2, and keeps that request ID replay-protected for the
pair's retention period. Version 1 state files load as version 2 and are written as version 2 on the next update.
Go and Swift clients can retry after an invitation expires and receive the same pairing. The macOS heartbeat task
now lives with the app window and is restarted when the relay address or host key changes. The Swift test handler
now uses explicit `self` and verifies that retry requests reuse the same ID.

Docker Go 1.27.4 verification on this diff passed `go test -race -buildvcs=false ./...`,
`go vet -buildvcs=false ./...`, and directory/server-client race tests repeated 20 times. Test binaries for
`internal/directory` and `internal/directoryclient` also cross-compiled for Windows amd64 and macOS arm64. The
quota regression fills replay usage through the reserved revoke capacity and verifies that retrying a cached
redeem returns the original pairing without quota admission. Independent re-review of final head
`427bebf59067a8041e5e922738b5d61c1b27b9af` found no actionable findings ([review log](https://github.com/zxcv859500/Aerodesk/pull/86#issuecomment-7510412476)).
Hosted Actions run [48015764269](https://github.com/zxcv859500/Aerodesk/actions/runs/48015764269) passed all Linux,
Windows, and macOS jobs, including Swift/Keychain tests, Apple Silicon app build, Windows executable builds, and
direct/TURN synthetic media checks. PR #86 was squash-merged as the feature's single commit; GitHub and
`origin/main` confirmed merge commit `68a9684a3cb153b3f0360920941c299c930a4af2`. Real Mac/Windows pairing and
external-network behavior remain unverified, so AD-027 remains incomplete.

### AD-033 paired-session authorization 가상 검증 (2026-12-08)

Docker Go 1.27.4에서 `go test -race ./...`, `go vet ./...`, Linux engine build과 Windows amd64·
macOS arm64 engine cross-build를 통과했습니다. Session-auth tests alter each signed audience/session/client/
host/pair/nonce/approval/expiry claim, forge the signature, and verify expired grants and server-signed
approval challenges are rejected. Directory integration tests cover wrong client/host keys, host denial,
pending-session cancellation, approval-only credential issuance, busy host, replay, session end, pairing
revocation, and the server signing key persisting outside the JSON state across reopen. Relay tests establish
synthetic WebRTC data channels over direct and forced local TURN paths, reject invalid role/token/room/pair
combinations before ICE disclosure, bound TURN credentials to the grant, and close active peers on revoke/end/
expiry. A focused relay authorization-expiry test passed five race-enabled repetitions.

The macOS host approval UI has SwiftUI tests for accessible button names/roles, keyboard activation, status
announcement, busy-state action handling, and controls at accessibility text size. Review of head
`5a1edcef52da612a87381eb54a6e45f9810e47ba` also found that native host startup supplied a legacy room,
which the engine correctly rejects alongside session credentials. It identified missing recovery of a live
host grant after an app restart and a missing retry path after session termination errors. The code now
passes an empty legacy room, and a host-signed `/v1/sessions/active` endpoint returns only that host's
unexpired approved grants. The Mac UI offers resume and end actions for recovered sessions and labels
termination retries. Go race/vet and Windows amd64/macOS arm64 engine cross-builds pass in Docker. That
prior head's macOS run `48050677639` failed because its busy-state test could not find the message in the
accessibility tree; the message and actions are now tested together in the reusable approval control. The
subsequent independent review found the busy-state test could skip missing approve/deny controls; it now
requires both controls in the accessibility tree before checking that disabled presses do not invoke a
decision. Head `91cfb3d29d9cec86085e64209653fb2aa40fe17a` compiled on macOS but run `48056254644` then showed
SwiftUI omitted the disabled buttons from the accessibility tree, and the Tab+Space approval event did not
reach the focused control. The buttons now explicitly remain in the accessibility tree while disabled; the
synthetic keyboard events carry the real window number and paired key-down/key-up events. The new hosted
macOS run `48057139655` and independent re-review on head `429857cd2bda0adf38a10666fbd22215da49a4c9` were
pending at the last update; its Linux and Windows jobs passed, while macOS remained queued. The review found
no remaining actionable issues. The workflow now runs branch-push checks only on `main`, leaving PR checks to
the `pull_request` event so a feature-branch push does not run duplicate jobs. PR run `48058159762` on head
`5b42ad7d5d787c4f675b6a17a474d2ecf9d6459a` then failed two macOS approval UI checks: SwiftUI removed disabled
buttons from the accessibility tree, and synthetic Tab+Space events did not activate approval. The controls
now remain accessible, and pressing one while busy displays and accessibility-focuses the reason. The first
nine pending rows have distinct visible approve/deny keyboard shortcuts; the new UI tests send the matching
keyboard events through the hosting `NSWindow`. On the next head `63df822a1a021985f13f0d23b146d086682dafa4`, run
`48061113385` passed Linux and Windows but the macOS Tab+Space UI test still failed. Independent re-review found
a P2: a busy button had no user-facing response. The controls now surface the busy reason immediately and assign
per-row keyboard shortcuts. On head `9ee8634655dfcd7563bc1e951012a480a75021ef`, macOS Swift compilation passed
but the test process exited with signal 11 in the keyboard approval test; Linux and Windows passed. Review of
head `41112325c364094a00ecea0115e821c638cdb834` then found two
items: busy feedback stayed after the host became available (P2), and separate single-row tests did not prove
per-row shortcut routing (P3). The current patch clears or refreshes feedback when availability changes, tests
busy-to-idle recovery, and exercises distinct shortcuts across two pending requests in `PairingManagementView`.
Run `48064035293` for head `4111232` passed Linux and Windows but its queued macOS job failed; it does not contain
the P2/P3 fixes. On head `70f23c3a854bf0588b0ab54b15f75901bcfa4788`, run `48066464033` again exited with signal
11 in the keyboard approval test after Swift compilation. Head `123e0943d1d6fd9b669ef9b301522290e217f9f5` then
replaced `sendEvent` with `NSWindow.performKeyEquivalent`, but run `48067077729` still exited with signal 11
when the keyboard UI test began. Linux and Windows race/vet, builds, direct WebRTC, and TURN jobs passed; macOS
Swift compilation and the Keychain, DirectoryClient, and paired-device store tests passed before the UI test
crashed. The independent review recorded this as a P1. The test harness now uses per-process Quartz `CGEvent`
key input and AppKit queue dispatch instead of constructing an `NSEvent`; it also checks the row-specific
shortcut hints and decision routing. The reviewer rechecked exact head `60d9e998be9c0b3d80787acc755837e382f8b405`
and reported no actionable findings ([review log](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7518518398)).
Run `48069153765` passed Linux and Windows, but macOS `swift test` still failed: accessibility lookup did not
find approval/denial controls in two UI tests, and the process also reported signal 11 without a stack. The test
windows now scroll their SwiftUI content to the session rows and activate before inspection; failure messages
include observed accessibility identifiers, and the workflow prints recent macOS `.ips` crash diagnostics.
Run `48071690343` passed Linux and Windows, including direct and TURN E2E, but macOS test compilation failed
before the UI tests ran: a `Bool` parameter shadowed the `scrollToBottom(in:)` helper. The same reviewer found
this P1 and a P2 in the `.ips` parser, which did not handle the metadata JSON object followed by the crash JSON
object ([review log](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7518732116)). The parameter is
renamed, and the workflow now uses Python's `json.JSONDecoder.raw_decode` to parse consecutive report objects and print the
faulting thread. Linux cannot compile or execute AppKit/SwiftUI. These virtual results do not verify physical
Mac capture/input permissions, VoiceOver use, Windows/macOS native clients, cross-device pairing, or external
network behavior. AD-033 remains in progress until macOS CI, PR review, and merge evidence are recorded.

Independent review of exact head `31978586e5b184b31f25523cca716d0cd12d2f10` found no actionable issues
([review log](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7518867137)). Run `48072707405`
passed Linux and Windows, but macOS UI tests could not find the SwiftUI accessibility identifiers. The tests
now begin accessibility traversal at `NSHostingView` and expand ignored accessibility children. They close
their windows with `defer`, and the approval test creates XCTest expectations only after finding both controls,
so a lookup failure does not leave UI state or unmet expectations behind. The next hosted macOS run and
same-reviewer review are pending.

The same reviewer rechecked exact head `233de0634f6166e5a70e4d93f7a481eed526fb97` and found one P3: the
recovered-session and two-row shortcut tests created expectations before accessibility lookup. Those tests now
create their expectations after all required controls and shortcut hints are found. Run `48074447826` passed
Linux; Windows was still running and macOS was queued when this correction superseded the head. The replacement
run and same-reviewer re-review are pending.

Carson re-reviewed exact head `968f656e402d9d950e0bff37f7d1ea6e89ea1e39` and found no actionable issues
([review log](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7519222811)). Its Actions run
`48075432245` failed while compiling the macOS UI test: Swift 6.1 reported that
`NSAccessibilityUnignoredChildren` was replaced by `NSAccessibility.unignoredChildren(from:)`. The UI tests
did not run. That API has been updated. On head `ac4f06857c19e004953bc42ea8e8d7bddac8ec28`, run `48076214906`
passed Linux and Windows in full. The macOS Swift build succeeded; Keychain (4), DirectoryClient (8), and paired
store (3) tests passed. The first SwiftUI test still found no accessibility identifiers, then `swift test` exited
with signal 11; no recent `.ips` report was present. The current working change queries accessibility trees from
both `NSWindow` and `NSHostingView`, pumps the AppKit run loop during view preparation, and reports raw child
count plus each discovered node's role and label on failure. This change's hosted verification and same-reviewer
review are pending.

On head `28db637c211549985103850fca32e47dc26e67f0`, run `48077504275` passed the full Linux and Windows jobs. The
macOS Swift build, Keychain (4), DirectoryClient (8), and paired store (3) tests passed. The first UI test still saw two
empty `AXGroup` nodes and no identifiers; no `.ips` report was produced, and `swift test` exited with signal 11. The
macOS job was first cancelled while waiting for a runner; the rerun reached the test and failed as described here. The
updated test harness sets the XCTest process activation policy to regular, orders the window forward, polls expected
accessibility identifiers for up to five seconds while pumping AppKit layout/events, and includes window/app state in
failure diagnostics. The new head's hosted macOS verification and same-reviewer review remain pending.

Run `48082484049` attempt 1 passed Linux and Windows but its macOS job was automatically cancelled after 15 minutes
without runner assignment. Attempt 2 reached the hosted macOS runner: Swift compilation and Core tests (4 Keychain,
8 DirectoryClient, 3 paired store) passed, but the first UI test still found no AX identifiers and `swift test` exited
with signal 11; no `.ips` report was generated. Diagnostics showed a visible window that was not key, an inactive
`NSApp`, and regular activation policy. The current follow-up calls `NSApp.finishLaunching()` before displaying the
window and explicitly makes it key/main after activation. Its hosted result and same-reviewer review remain pending.

After that failure, local Cloud Docker verification on Go 1.27.4 passed `go test -race ./...`, `go vet ./...`,
and engine cross-builds for Windows amd64 and macOS arm64 (`-buildvcs=false` for the bind-mounted checkout).
The workspace has no Swift/Xcode toolchain, so the changed SwiftUI controls and keyboard tests still require the
hosted macOS job; they are not counted as verified until that job passes.

Head `067d3c2053016d25a9a075170d8f47f9e0a1f71a` run `48086899342` again passed Linux and Windows. GitHub
cancelled its macOS job after 15 minutes without assigning a runner. A follow-up temporarily changed the label to
`macos-14`; run `48093646482` cancelled that job immediately without assigning a runner. GitHub's published runner
labels list `macos-15` (Apple silicon) and `macos-15-intel`, but not `macos-14`, so the workflow was restored to
`macos-15`. Neither cancelled attempt supplies macOS test evidence; the new hosted run and same-reviewer review
remain pending.

Run `48094226647` on head `d29be6f7f087c26f67a9eec70f060cfa64450318` used the supported macOS 15.8.2 arm64 runner.
Swift compilation and all 15 Core tests passed; the first SwiftUI accessibility test still found an inactive app,
non-key window, and only empty `AXGroup` nodes, then exited with signal 11 without an `.ips` report. Linux and Windows
passed. The UI test now briefly enters `NSApplication.run()` so AppKit can process application activation events, then
reasserts the key window; diagnostics also report whether the application event loop is running. This change needs a
fresh hosted run and same-reviewer review.

On head `862c9b219fa2677968a2c5ae217930a88cde7cd7`, run `48096568347` passed Linux and Windows and all 15 macOS
Core tests. The brief application event loop made both `NSApp.isActive` and `NSWindow.isKeyWindow` true, but the SwiftUI
accessibility traversal still saw only empty `AXGroup` nodes and the test process exited with signal 11; no `.ips` report
was found. The test now hosts the root view through an `NSHostingController` attached as the test window's content
view controller, matching the normal AppKit/SwiftUI hosting lifecycle. Fresh macOS CI and same-reviewer review remain.

Run `48097687856` on head `b1ed7427dae3025e12833faaf9cce235ab57896f` passed Linux, Windows, and all 15 macOS Core
tests. The accessibility test still found no identifiers; diagnostics showed the `NSHostingController` view had a
`176×0` frame. The test now preserves the original window content size as the hosting controller's preferred size,
disables automatic preferred-size changes, and explicitly sizes the hosted view before querying accessibility.
Fresh hosted macOS verification and same-reviewer review remain pending.

Run `48098789231` on head `c2553c2b901ea16738aea4793b12431d5e525da4` passed Linux and Windows. The macOS Swift
package build completed, but XCTest produced no test output for over six minutes and the run was canceled; cleanup
terminated the orphaned `xctest` process. The test no longer calls `NSApplication.run()` with the controller-hosted
view, and the Swift test step now has a three-minute timeout so a stalled harness is bounded. The result is not a pass;
fresh hosted macOS verification and same-reviewer review remain pending.

Run `48100880117` on head `275e4442be6ec9e25a60e39c24715bb8bd9a533d` passed the 15 macOS Core tests, then failed
the first UI test: the window was 900×700 but not key, `NSApp` was inactive, and the SwiftUI AX tree contained no
identifiers. Windows passed; the Linux job was still running when this head was replaced, then was canceled and is not
counted. An attempted early `XCTSkip` for the inactive GitHub runner did not avoid the crash.

Run `48102806127` on head `bcc6627764b04f58eb3525426e8501ba5c81a986` passed Linux, Windows, and all 15 macOS Core
tests; the first XCTest UI case still exited with signal 11 before producing a skip result. Hosted macOS CI now executes
only `swift test --package-path macos --filter AeroDeskCoreTests`. The Swift package still compiles its UI test target,
but does not execute AppKit accessibility tests in the inactive runner. The model retry test moved into Core so it
remains part of the hosted virtual checks. The UI suite can be run with
`swift test --package-path macos --filter AeroDeskUITests.SessionApprovalAccessibilityTests` in a logged-in Mac
session. No accessibility or keyboard pass is inferred; AD-033 remains incomplete until that external GUI check.
The Swift test step has a three-minute timeout, and Playwright install steps have ten-minute timeouts.
Run `48104315511` on head `0684d55a1f086019aec66c1ced0da9c26b4b98d6` left the `macos-15` ARM job queued under a
published capacity constraint. The workflow now uses the documented `macos-15-intel` runner for Core tests while
keeping the app's Apple Silicon arm64 cross-build; that head's Linux and Windows jobs were still running when replaced.

### AD-033 headless SwiftUI approval contracts (2026-12-10)

PR [#95](https://github.com/zxcv859500/Aerodesk/pull/95) adds a separate `AeroDeskViewContractTests` target with
ViewInspector 0.10.2 pinned to commit `a6fcac8485bc8f57b2d2b55bb6d97138e8659e4b`. The target inspects the SwiftUI approval
actions without creating an `NSWindow` and checks accessible names, hints, identifiers, denial role, busy-host guidance,
and approval/denial callback routing. Hosted macOS CI runs it with
`swift test --package-path macos --filter AeroDeskViewContractTests`.

The first run [#48595064927](https://github.com/zxcv859500/Aerodesk/actions/runs/48595064927) failed before tests because
SwiftPM requires `products` to precede `dependencies` in the package manifest. Independent review of head
`d47aea1b984ef478581bc04e329404b8df83157c` also found a race in the busy-state test: its synchronous assertion could run
before the button's `Task` reached the decision handler. The manifest declarations were reordered, and the test now waits
on an inverted expectation for one second. Re-review of head `0fb763689fdd79b85d7d6f379a55fe168ae86f22` found a second
race in the denial test: waiting only for handler entry did not prove the decision completed or that the host-start callback
stayed unused. The current change waits for the denied status, verifies that the pending request was removed, and waits on
an inverted host-start expectation. Run [#48596807119](https://github.com/zxcv859500/Aerodesk/actions/runs/48596807119)
compiled the Swift app and test targets and passed all 21 Core tests, but all four new contract tests failed: ViewInspector
0.9.11 could not invoke SwiftUI's current `ButtonAction`, and SwiftUI omitted the explicit `.accessibilityHidden(false)`
modifier from its representation. The dependency was first pinned to ViewInspector 0.10.5 at revision
`2dacb6e514be19379c605a5a11564d0f3fea89d9`, but exact-head run [#48601835577](https://github.com/zxcv859500/Aerodesk/actions/runs/48601835577)
failed compiling its `GlassEffectTransition` inspection because that SwiftUI type is absent from the hosted macOS 15 SDK.
The setup run [#48599026835](https://github.com/zxcv859500/Aerodesk/actions/runs/48599026835) was cancelled after Homebrew's
FFmpeg installation remained in progress for more than nine minutes. Run [#48604016232](https://github.com/zxcv859500/Aerodesk/actions/runs/48604016232)
also remained on that install step for more than seven minutes after auto-update was disabled, so it was cancelled before
native tests ran. The macOS job no longer installs Playwright/FFmpeg or repeats the synthetic direct/TURN E2E; Linux and
Windows continue to run those E2E paths. The macOS lane retains Swift app/contract tests, Go and browser unit checks,
Apple Silicon app/DMG packaging, and Go builds. The dependency is pinned instead to upstream ViewInspector 0.10.2 commit
`a6fcac8485bc8f57b2d2b55bb6d97138e8659e4b`; its release notes include the Swift 6 `Button.tap()` fix, and this revision
does not contain the macOS 26-only `GlassEffectTransition` inspection. The tests no longer assert the omitted false
modifier. Exact-head Actions run [#48606949306](https://github.com/zxcv859500/Aerodesk/actions/runs/48606949306)
passed Linux, macOS, and Windows. The macOS job passed the Swift app/test build, 21 Core tests, all four contract tests,
Apple Silicon app/DMG packaging and lifecycle, and Go builds. Linux and Windows passed synthetic direct/TURN E2E; Windows
also passed UI Automation and installer lifecycle. Independent review of head `e99c5a62b368d2ec9417131739c38ab8a58a2ce2`
found no actionable issues ([review log](https://github.com/zxcv859500/Aerodesk/pull/95#issuecomment-7594974176)).
PR [#95](https://github.com/zxcv859500/Aerodesk/pull/95) was squash-merged as
`2a137c8e2c6c36f337f9a24b31d631cdf093718c`; GitHub reports merged and `origin/main` points to the same merge commit.
This verifies SwiftUI value/action contracts, not the macOS accessibility tree, actual keyboard event delivery, large-text
layout, VoiceOver, permissions, or physical-device behavior. AD-033 remains incomplete; further virtual coverage continues.

## GitHub Actions 운영체제 검증

`.github/workflows/ci.yml`은 Linux·Windows runner에서 합성 direct/TURN 경로를 실행하고,
각 OS runner에서 플랫폼별 빌드와 계약 시험을 실행합니다.

- `ubuntu-latest`: Go race/vet, 브라우저 단위 테스트, 직접 WebRTC와 로컬 TURN E2E.
- `macos-15-intel`: Go·브라우저 단위 시험, Swift 앱·계약 시험, Apple Silicon arm64 앱/DMG 빌드. 중복 fixture 기반
  direct/TURN E2E는 실행하지 않으며 Linux·Windows job에서 계속 검증합니다.
- `windows-latest`: Go race/vet, 브라우저 단위 테스트, 저장소 fixture 기반 직접/TURN E2E와 `.exe` 실행 파일 경로.

이 CI는 운영체제별 컴파일·합성 영상·브라우저 경로를 확인하지만, 실제 Mac의
ScreenCaptureKit TCC, VideoToolbox 하드웨어 인코더, CGEvent 권한, RDP와의 지연
비교, 서로 다른 인터넷망의 연결은 확인하지 않습니다. 각 작업 ID는 해당 Actions
실행 결과와 별도의 실기기·외부망 기록이 있을 때만 완료로 표시합니다.

## Azure Pipelines 대체 실행

`azure-pipelines.yml`은 같은 Linux·macOS·Windows 검증을 Azure Pipelines hosted
agent에서 실행합니다. Azure DevOps 프로젝트에서 GitHub 저장소를 연결하고 이
파일을 pipeline으로 등록하면 PR과 `main` push를 기준으로 세 stage가 실행됩니다.
이 방식은 GitHub Actions의 artifact/cache 저장공간과 분리됩니다. 파이프라인을
연결하기 전에는 설정 파일만 존재하는 상태이므로 CI 검증 완료로 기록하지 않습니다.

`act` 같은 로컬 GitHub Actions 실행기는 Linux 컨테이너 검증에는 유용하지만,
Linux에서 Windows/macOS hosted runner를 재현하지 않으므로 이 작업의 Windows
`.exe` 경로와 macOS Swift/Apple Silicon 빌드 판정에는 사용하지 않습니다.

## 검증 방법

| 범위 | 방법 | 확인할 것 |
| --- | --- | --- |
| Go | `go test -race ./...`, `go vet ./...` | 인증, 잘못된 메시지, 세션 수명, 프레임 파싱, 동시성 |
| 브라우저 입력 계산 | `npm --prefix web test` | 영상 여백 좌표, 범위, 버튼/키 동작 등 실제 helper 테스트 |
| 합성 영상 E2E | 자동 브라우저 + 저장소의 H.264 fixture | 협상, 실제 영상 디코딩, 데이터 채널, 종료/재접속 |
| Mac 앱 빌드 | `AERODESK_MACOS_SDK=/path/to/sdk ./scripts/build-macos.sh` on macOS | 지정 SDK의 Swift/API/링크 오류, arm64 번들, helper 포함 |
| Mac 캡처·입력 | M2 이상 Mac의 직접 조작 | 아래 실제 하드웨어 점검 |
| 인터넷 | 서로 다른 두 네트워크 | 직접 경로와 TURN 경유 경로 각각 |
| 제한망 | UDP 차단/패킷 손실 주입 | TURN/TCP 동작, 복구·품질·지연 변화 |

합성 영상 E2E는 Go, Node.js와 Playwright Chromium이 설치된 개발 환경에서 다음 순서로
실행합니다. 입력 영상은 저장소의 테스트 fixture를 사용하며, 두 번째 실행은 테스트용 TURN 서버를 사용합니다.

```sh
npm ci
npx playwright install chromium
go build -o build/aerodesk-engine ./cmd/aerodesk-engine
go build -o build/turn-fixture ./scripts/turn-fixture
npm run test:e2e
E2E_TURN=1 npm run test:e2e
```

이 시험은 합성 H.264와 입력 메시지의 전달을 검증합니다. 인터넷에 배포한 coturn,
실제 Mac의 ScreenCaptureKit/VideoToolbox/CGEvent를 검증하는 시험은 아닙니다.

### macOS SDK 선택

`scripts/build-macos.sh`는 `AERODESK_MACOS_SDK`가 있으면 해당 SDK 경로를
SwiftPM의 `--sdk`와 `SDKROOT`에 함께 사용합니다. 지정하지 않으면 설치된
검증 SDK `MacOSX26.5.sdk`를 먼저 찾고, 없을 때 `xcrun --sdk macosx
--show-sdk-path`의 현재 SDK를 사용합니다. 선택한 경로는 빌드 로그에 출력됩니다.

2026-12-04 검증에서 Apple M2 (Mac14,2), macOS 27.2.1, CLT 27.2.0,
Swift 6.4.2 환경을 사용했습니다. `xcrun --sdk macosx --show-sdk-path`는
`MacOSX27.2.sdk`를 반환했지만, SDK를 지정하지 않은 기본
`./scripts/build-macos.sh`는 설치된 `MacOSX26.5.sdk`를 자동 선택해 성공했습니다.
생성 앱은 arm64이며 Mach-O 최소 OS 버전은 macOS 14.0입니다. 스크립트와 별도로
실행한 `codesign --verify --deep --strict dist/AeroDesk.app`도 통과했습니다.

빌드는 `H264Encoder.swift`의 `Optional<AnyObject>` 포인터 경고와 CLT의 두 linker
search path 경고를 출력했지만 종료 코드 0으로 완료됐습니다. 이 검증은 SDK 자동
선택·앱 빌드·ad hoc 서명만 확인합니다. CLT 27.2 SDK 자체에서는 SwiftUI `@State`의
`SwiftUIMacros.StateMacro` 구현을 찾지 못해 직접 빌드가 실패한 상태이며, 최신 SDK가
지원된다고 판정하지 않습니다. 실제 캡처·TCC 권한·하드웨어 인코더·CGEvent 입력은
별도 실기기 검증 대상입니다.

SDK 선택을 재현할 때는 기본 명령을 우선 사용하고, 필요하면 다음처럼 SDK 경로를
명시합니다. SDK와 CLT/Xcode 버전, 선택 경로를 결과에 함께 기록합니다.

```sh
./scripts/build-macos.sh
codesign --verify --deep --strict dist/AeroDesk.app
```

자동 선택을 우회해야 할 때만 다음처럼 SDK를 직접 지정합니다.

```sh
AERODESK_MACOS_SDK=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk \
./scripts/build-macos.sh
```

최신 SDK에서 SwiftUIMacros 플러그인이 제공되는 조합은 별도 Mac/Xcode 검증 전까지
지원된다고 판정하지 않습니다.

### 2026-12-04 Mac 실기 캡처·인코더 검증 — 진행 중

Apple M2 (Mac14,2), macOS 27.2.1, CLT 27.2.0, Swift 6.4.2에서 SDK 26.5로
수정 전후 앱을 빌드하고 실행했습니다. 첫 실행에서 ScreenCaptureKit이 화면 1
(1470 × 956)을 열거했으나, H.264 인코더 시작은 `하드웨어 H.264 인코더를 사용할 수
없습니다.`로 실패했습니다.

원인은 인코더 선택 사양에 `kVTVideoEncoderSpecification_EnableLowLatencyRateControl`을
하드웨어 필수 조건과 함께 넣은 뒤, 하드웨어 사용 속성을 조회한 것이었습니다. 앱과
같은 H.264 설정을 쓰는 독립 VideoToolbox probe에서 하드웨어 필수 조건만 사용하면
세션 생성과 속성 조회가 성공하고 `true`를 반환했습니다. 저지연 rate-control 옵션을
추가하면 세션 생성은 성공하지만 속성 조회가 `-12900` (`kVTPropertyNotSupportedErr`)
으로 실패했습니다. Apple 문서상 하드웨어 필수 조건은 지원되지 않으면 세션 생성을
실패시키며, 저지연 rate-control 사양은 High 프로필만 지원합니다. AeroDesk는 WebRTC
호환성을 위해 Constrained Baseline 프로필을 사용하므로 저지연 선택 사양을 제거하고,
하드웨어 확인 오류를 실제 OSStatus로 보고하도록 수정했습니다. [하드웨어 필수 조건](https://developer.apple.com/documentation/videotoolbox/kvtvideoencoderspecification_requirehardwareacceleratedvideoencoder),
[저지연 rate-control 조건](https://developer.apple.com/documentation/videotoolbox/kvtvideoencoderspecification_enablelowlatencyratecontrol).

수정본 `./scripts/build-macos.sh`와 `codesign --verify --deep --strict`
검증은 통과했습니다. 화면 기록 목록에 남아 있던 이전 빌드의 TCC 코드 요구사항이
새 빌드의 CDHash와 일치하지 않아 `CGPreflightScreenCaptureAccess()`가 거부를
반환하고 있었습니다. 이전 항목을 제거하고 `/Users/jonadan/Applications/AeroDesk-validation.app`
을 다시 등록한 뒤 화면 기록 사전 확인이 허용됐습니다. 손쉬운 사용 항목도 현재 검증
앱을 다시 등록하고 재실행해 허용 상태를 확인했습니다. Accessibility 항목도
승인된 검증 앱 범위에서 초기화 후 재등록하고 앱을 재실행하자 새 프로세스의
`AXIsProcessTrusted()`가 허용 상태를 인식했습니다. 공유 중 호스트의 키보드·마우스
제어 스위치가 활성화되는 것까지 확인했습니다. 이는 권한 인식과 UI 게이팅 검증이며,
실제 CGEvent 입력 전달 검증은 아닙니다.

같은 날 검증 앱을 다시 빌드한 뒤에는 고정 경로 앱의 CDHash가
`33e4993a9225dab7e1459aa2402a3afadb33122a`였고, 시스템 설정의 손쉬운 사용 목록에는
앱이 허용 상태로 표시됐지만 AeroDesk 설정 화면은 권한을 인식하지 못했습니다. 따라서
호스트의 키보드·마우스 제어 스위치도 비활성 상태였습니다. 원인은 확정하지 않았습니다.
현재 빌드를 손쉬운 사용 목록에 다시 등록하려고 기존 항목 제거를 선택했을 때 macOS가
Touch ID 인증을 요구했습니다. 취소해 항목을 변경하지 않았으며, 입력 이벤트도 보내지
않았습니다. 앞선 허용 판정은 그때 재등록한 빌드에만 해당합니다.

수정본에서 ScreenCaptureKit이 화면 1 (1470 × 956)을 열거하고 `SCStream` 캡처를
시작했습니다. `H264Encoder`는 하드웨어 인코더를 필수로 요구하고 실제 하드웨어 사용
속성이 `true`가 아니면 생성을 실패하도록 되어 있으므로, 캡처 시작 성공은 수정된
하드웨어 H.264 초기화도 통과했음을 확인합니다. 로컬 AeroDesk 뷰어가 연결됐고 실제
Mac 화면 프레임을 표시했습니다. 첫 로컬 뷰어 연결은 확인했지만 정지 화면의 첫 프레임과
재연결은 아직 시험하지 않았습니다.

#### AeroDesk 세션의 잠자기 assertion

2026-12-04 검증 앱에서 화면 기록 권한이 허용된 상태로 로컬 릴레이
`127.0.0.1:3001`을 설정하고 공유를 시작했습니다. 공유 시작 후 `pmset -g assertions`에
실행 중 AeroDesk PID가 소유한 `PreventUserIdleSystemSleep` assertion과
`AeroDesk active remote session` 이름이 나타났습니다. 앱의 공유 중지 버튼을 누른 뒤
UI가 `공유 중지됨`으로 바뀌었고, 같은 `pmset` 검색에서 assertion이 더는 나타나지
않았습니다. 이 세션에는 뷰어를 연결하지 않았으며 외부 네트워크나 입력 이벤트도 사용하지
않았습니다. 확인한 범위는 실제 앱의 assertion 생성·해제 수명주기입니다. macOS가 장시간
잠들지 않는지와 덮개를 닫았을 때 동작은 별도로 검증해야 합니다.

#### 패널 절전 중 캡처 복구

2026-12-04 첫 화면 절전 시험에서는 공유 중 `pmset displaysleepnow`를 실행하자
ScreenCaptureKit delegate가 `캡처할 디스플레이 또는 윈도우를 찾는 데 실패함` 오류를
보고했습니다. AeroDesk는 오류와 함께 공유를 종료하고 `PreventUserIdleSystemSleep`
assertion을 해제했습니다. 이를 재현한 뒤 `SCStream`의 종료 오류를 일시적 캡처 중단으로
처리하고, 공유 세션과 릴레이 연결을 유지한 채 디스플레이 목록과 새 캡처 시작을 1초 간격으로
재시도하도록 수정했습니다. 재시도는 이전 캡처 객체를 HostModel에서 먼저 분리한 뒤 비동기
중지를 기다려 종료 콜백이 복구 세션을 닫지 않도록 하고, 대체 디스플레이를 고르면 화면 ID와
입력 좌표 경계도 동기화합니다. 재시도 중에는 원격 제어를 끄고 눌린 키·버튼을 해제합니다.
ScreenCaptureKit의 사용자 중지 코드는 재시도가 아닌 정상 공유 종료로 처리합니다.

같은 날 수정본을 고정 경로 검증 앱에 설치해 다시 시험했습니다. `pmset displaysleepnow` 뒤
AeroDesk 프로세스와 잠자기 assertion이 유지됐고, `caffeinate -u -t 1`로 패널을 깨운 뒤 앱 상태가
`접속 대기 중`으로 복귀했습니다. 공유를 정상 중지한 뒤 assertion도 사라졌습니다. 이번 반복
시험은 로컬 릴레이만 사용했고 뷰어 연결·입력은 보내지 않았습니다. 따라서 확인된 것은 ScreenCaptureKit 스트림의
재시작과 호스트 공유 상태 복구까지이며, 패널이 꺼진 동안 원격 뷰어가 계속 새 프레임을 받는지는
검증하지 않았습니다.

이후 새 로컬 빌드에서도 실앱 화면 전달을 확인했습니다. Apple M2 Mac14,2·macOS 27.2.1에서
`./scripts/build-macos.sh`로 만든 `dist/AeroDesk.app`을 실행했고, 앱 설정이 화면 기록과
손쉬운 사용을 모두 `허용됨`으로 인식했습니다. 로컬 relay `127.0.0.1:3001`에 공유를 시작하고
Chrome 로컬 뷰어를 연결해 화면 1 (1470×956)의 실제 Mac 프레임이 표시되는 것을 확인했습니다.
시험 뒤 뷰어 연결과 공유를 중지했습니다. 키보드·마우스 입력은 보내지 않았고, 같은 Mac의
루프백 시험이므로 외부망 연결·외부 클라이언트·무인 접속 통과 근거가 아닙니다.

#### 2026-12-07 현재 빌드의 권한·공유 시작 재검증

M2 Mac14,2·macOS 27.2.1에서 `dist/AeroDesk.app` (bundle ID
`io.aerodesk.host`, ad-hoc CDHash `fa87c37053912cbf898c15a1ab0eae91f80c2939`)을
화면 기록 목록에 추가하고 토글을 켰지만, 새 프로세스의 `CGPreflightScreenCaptureAccess()`는
거부를 반환했습니다. 해당 앱의 ScreenCapture TCC 승인만 초기화하고 같은 빌드를 다시 등록한
뒤 종료·재실행하자 앱 설정이 `허용됨`을 표시했습니다. 이는 이전 임시 서명 빌드의 권한 기록과
현재 실행 코드 식별자가 일치하지 않았던 것으로 판단합니다. ad-hoc 서명 해시는 빌드마다 달라질
수 있어 새 빌드에서는 권한을 다시 등록해야 할 수 있습니다.

허용된 앱에서 ScreenCaptureKit이 내장 화면 1 (1470×956)을 열거했습니다. 시스템 정보에는
내장 Liquid Retina 디스플레이 2560×1664, Retina, 온라인으로 표시됐습니다. 로컬 릴레이
`127.0.0.1:3001`을 설정하고 AeroDesk 공유를 시작했습니다. 실행 중 앱 PID의
`PreventUserIdleSystemSleep` assertion이 `pmset -g assertions`에 나타났습니다.
`H264Encoder`는 하드웨어 가속 인코더를 필수로 생성하고 사용 속성이 `true`가 아닐 때 실패합니다.
따라서 이 공유 시작과 이어진 실제 수신 프레임으로 하드웨어 인코더 경로가 동작한 것을 확인했습니다.
같은 Mac Chrome에서 일회용 링크로 보기 전용 연결을 열자 58 fps 수신, 손실 0%, 왕복 1 ms,
수신 대역폭 0.70–1.48 Mbps가 표시됐습니다. 연결을 한 차례 종료하고 같은 링크로 다시
연결한 뒤에도 58 fps와 손실 0%를 확인했습니다. AeroDesk의 원격 제어는 허용하지 않았고
실제 클릭·키 입력은 보내지 않았습니다. 검증 뒤 Chrome 탭을 닫고 AeroDesk 공유를 중지했으며,
잠자기 assertion이 사라지고 로컬 릴레이 수신 포트가 닫힌 것을 확인했습니다.

뷰어가 연결되기 전 AeroDesk 상단 상태는 `중계 서버 연결 중`에 남았으나 연결 후
`원격 사용자 연결됨`으로 바뀌었습니다. 별도 로컬 Go 호스트 클라이언트는 같은 릴레이에서
`ready` 응답을 받았습니다. 대기 상태가 늦게 갱신된 원인은 확정하지 않았습니다. 이 실행은
내장 디스플레이가 온라인인 Mac의 로컬 루프백 시험이며, 디스플레이가 연결되지 않았거나
패널이 꺼진 상태의 영상 수신은 검증하지 않습니다.

#### 2026-12-07 패널 절전 중 스트림 동작

M2 MacBook Air에서 일반 Chrome 뷰어를 열어 둔 채 `pmset displaysleepnow`를 실행한 첫 시도는
Chrome의 macOS `NoDisplaySleepAssertion` (`Video Wake Lock`)이 약 1초 만에 패널을 다시 켜서
유효한 패널 꺼짐 구간을 만들지 못했습니다. 이 결과를 스트림 복구 통과로 사용하지 않았습니다.

이후 viewer를 headless Chrome으로 실행해 동일한 로컬 AeroDesk 공유에 연결했습니다. 2026-12-07
09:52:16 +0900에 패널을 끄고 09:53:19에 `caffeinate -u -t 1`로 깨워 약 63초 동안 꺼진 상태를
유지했습니다. 패널이 꺼진 동안 AeroDesk 프로세스, viewer의 연결 상태 및
`PreventUserIdleSystemSleep` assertion은 유지됐습니다. 다만 viewer의 실제 프레임 카운터는
3,867에서 멈췄고 Swift 호스트의 256 표본 `host-frame-timing` 로그도 패널이 꺼지기 직전부터
중단됐습니다. 화면을 깨운 뒤 연결을 새로 맺지 않은 상태에서 호스트 로그와 영상 프레임이 다시
증가했습니다. 이 시험은 공유 세션과 연결이 살아 있어도 디스플레이가 꺼지면 캡처·전송할 새 화면
프레임이 나오지 않음을 보이며, 패널이 다시 켜졌을 때 자동 복구됨을 보입니다.

시험 대상은 물리적으로 연결된 내장 Liquid Retina 패널을 꺼 둔 MacBook이었습니다. 내장 패널을
분리하거나 외부 모니터 없이 디스플레이가 열거되지 않는 상태, 덮개를 닫은 상태, 실제 시스템
잠자기를 시험하지 않았습니다. 따라서 이 결과는 전원만 켜진 무디스플레이 MacBook 지원을
입증하지 않으며 현재 핵심 요구사항은 미완료입니다.

Apple은 `PreventUserIdleDisplaySleep`이 유휴 시간에 따른 화면 끄기를 막는 assertion이며,
이미 꺼진 화면이나 덮개를 닫은 휴대용 Mac을 켜는 기능은 아니라고 설명합니다. 따라서 기존
`PreventUserIdleSystemSleep` assertion이나 화면 절전 방지 assertion을 디스플레이 없는 작동의
대안으로 판정하지 않습니다. [PreventUserIdleDisplaySleep](https://developer.apple.com/documentation/iokit/kiopmassertiontypepreventuseridledisplaysleep),
[SCStreamError](https://developer.apple.com/documentation/screencapturekit/scstreamerror).

#### 디스플레이 없는 MacBook 요구사항

사용자가 추가로 명확히 한 필수 요구사항은 외장 모니터와 켜진 내장 패널 없이 MacBook의
전원만 켜져 있어도 원격 화면을 캡처하고 제어하는 것입니다. 현재 호스트는
`SCShareableContent`가 반환한 `SCDisplay`만 선택하며 목록이 비면
`캡처할 수 있는 화면이 없습니다.`로 중단합니다. 가상 디스플레이를 만드는 코드는 없습니다.
공유 시작 시 IOKit `PreventUserIdleSystemSleep` assertion을 만들고 세션 중지·앱 종료 때
해제하도록 했습니다. 이는 사용자 유휴로 인한 시스템 잠자기만 막으며, 디스플레이 잠자기나
덮개 닫기 동작을 막는 것으로 간주하지 않습니다. CLT의 `MacOSX26.5.sdk`를 사용하는
`./scripts/build-macos.sh`가 통과했고, 독립 IOKit probe에서 assertion 생성과 해제를
확인했습니다. 실제 AeroDesk 세션에서는 패널 절전 때 ScreenCaptureKit이 중단되는 것을
재현했고, 복구 처리 뒤 패널 복귀 후 앱이 캡처 대기 상태로 돌아오는 것까지 확인했습니다.
실제 시스템 잠자기 억제 효과와 화면이 연결되지 않은 상태의 캡처는 검증하지 않았습니다. Apple은
`SCDisplay`를 Mac에 연결된 물리 디스플레이로 설명합니다. Apple Screen Sharing의 High
Performance 연결은 Apple silicon 및 macOS Sonoma 14 이상 Mac에서 1개 또는 2개의 가상
디스플레이를 선택할 수 있지만, 이 동작은 Apple의 Mac-to-Mac 화면 공유 세션 기능입니다.
AeroDesk가 그 화면을 직접 만들거나 선택하는 공개 API는 아니며, 현재 AeroDesk Windows 뷰어가
그 세션을 요청하는 경로도 없습니다. [SCDisplay](https://developer.apple.com/documentation/screencapturekit/scdisplay),
[Apple Screen Sharing의 가상 디스플레이](https://support.apple.com/en-az/guide/mac-help/mchl1883115d/27/mac/27).

2026-12-04 API 조사에서 설치된 CLT SDK의 공개 CoreGraphics 헤더와 Apple 개발자 문서에
호스트 Mac용 `CGVirtualDisplay` 생성 선언을 찾지 못했습니다. CoreGraphics 바이너리 stub에
같은 이름의 심볼은 있지만, 이것만으로 공개·지원 API라고 볼 수 없습니다. 별도로 IOKit
SDK 헤더 `IOKit.framework/Headers/hidsystem/IOHIDLib.h`에는
`IOHIDRegisterVirtualDisplay`, `IOHIDUnregisterVirtualDisplay`,
`IOHIDSetVirtualDisplayBounds` 선언이 있습니다. 바로 위 주석은 `Used by Window Server only`이며
세 함수 모두 macOS 11부터 deprecated로 표시됩니다. 따라서 이 선언은 제3자 AeroDesk 앱이
사용할 수 있는 지원 계약을 뜻하지 않습니다. Apple 문서에서 이를 제3자 앱용으로 안내하는
방법이나 권한을 찾지 못했고, 일반 앱에서 동작하는지도 시험하지 않았습니다. 이 API를
헤드리스 지원 경로로 간주하지 않습니다.

Apple의 `PGDisplay`는 가상화 앱이 가상 머신 게스트에 제공하는 화면이며, DriverKit 문서도
USB·Serial·NIC·HID 등 드라이버 계열을 설명할 뿐 일반 Mac 호스트용 가상 디스플레이 API를
제공하지 않습니다. [PGDisplay](https://developer.apple.com/documentation/paravirtualizedgraphics/pgdisplay),
[DriverKit](https://developer.apple.com/documentation/driverkit).

2026-12-06 런타임 조사에서는 설치된 CoreGraphics의 Objective-C 런타임에
`CGVirtualDisplayDescriptor`, `CGVirtualDisplay`, `CGVirtualDisplayMode` 클래스와
`initWithDescriptor:`, `applySettings:`, `initWithWidth:height:refreshRate:` 선택자가
노출되는 것만 조회했습니다. 공개 SDK 헤더에는 선언이 없으며, 디스플레이 생성·설정 호출은
하지 않았습니다. 런타임 심볼 발견은 공개 지원이나 배포 적합성의 근거가 아닙니다.

디스플레이 없는 MacBook 지원은 현재 공개 API 근거만으로 AeroDesk 단독 기능으로 구현할 수
없습니다. Apple Screen Sharing 세션에 의존하면 별도의 Apple 클라이언트가 만드는 세션이
필요합니다. 비공개 `CGVirtualDisplay` 경로는 로컬 runtime introspection 외에 지원 계약이나
호환성 검증이 없으므로, 이를 시제품으로 다룰지 또는 제품 요구사항을 조정할지 결정이
필요합니다. `IOHIDRegisterVirtualDisplay`는 헤더에 선언되어 있어도 Window Server 전용 주석과
macOS 11 deprecation 때문에 지원 경로로 선택하지 않았습니다. 어느 경로도 AeroDesk의 독립
호스트 기능으로 구현·검증하지 않았으며, 결정 전에는 가상 화면 생성을 완료 처리하지 않습니다.

따라서 디스플레이가 연결되지 않은 MacBook의 가상 화면 생성, 캡처 및 원격 입력은
미검증이며 현재 지원되지 않습니다. 시작 시 `SCShareableContent`에 화면이 없으면 공유를
시작할 수 없고, 공유 중 패널 절전 뒤에는 화면이 돌아올 때까지 스트림 재시작을 기다립니다.
로그인된 사용자 세션은 유지된다는 조건으로 실제 디스플레이 없는 MacBook에서 별도 확인해야
합니다. 외장 디스플레이와 Retina 배율도 미검증입니다.

## AD-020 텍스트 클립보드 검증

2026-12-07 M2 MacBook Air (Mac14,2, macOS 27.2.1)에서 AeroDesk 호스트와 같은 Mac의
Chrome viewer를 loopback relay로 연결해 전송 경로를 시험했습니다. 원래 사용자 클립보드
내용을 시험 전에 보관하고, 시험 뒤 PNG 항목 1개와 1,951,960바이트 원본이 SHA-256까지
일치하게 복원됐음을 확인했습니다.

초기 브라우저 쪽 `navigator.clipboard` 시험은 시스템 pasteboard와 분리된 메모리 어댑터를
사용했습니다. 그 시험은 브라우저↔호스트 메시지 전달을 확인했지만 실제 Chrome 권한 UX를
확인하지 않았습니다. 아래 2026-12-07 후속시험에서 Chrome 권한 요청과 viewer 동작을
추가로 확인했습니다. Safari 동작은 아직 확인하지 않았습니다. 초기 호스트 시험은 macOS
시스템 클립보드에서 실제 데이터를 읽고 썼습니다.

- 브라우저→Mac의 고유 시험 문자열이 macOS 클립보드에 정확히 기록됐습니다.
- Mac→브라우저에서 `host-to-browser-한글\nline2\r\n끝` 33 UTF-8바이트가 바이트 단위로
  일치했습니다.
- 양방향으로 8,192 UTF-8바이트가 정확히 전달됐습니다. 브라우저→Mac의 8,193바이트는
  한도 초과로 거부됐고 기존 Mac 클립보드가 유지됐습니다. Mac→브라우저 초과값은 보내지
  않았습니다.
- 이 메모리 어댑터 시험에서는 연결 종료 뒤 임시 텍스트 잔류와 실제 OS pasteboard 연동을
  확인하지 않았습니다. 별도 Chrome 후속시험은 아래에 기록하며, Safari와 완전한 왕복 내용
  대조는 남아 있습니다. 이 검증만으로 AD-020을 완료 처리하지 않습니다.

### 실제 Chrome 권한·viewer 후속시험 (2026-12-07)

M2 MacBook Air (Mac14,2, macOS 27.2.1)의 loopback Chrome viewer에서 시험용 빈 TextEdit에
클립보드 샘플을 준비했습니다. Chrome은 `127.0.0.1`에서 복사된 텍스트와 이미지에 접근하는
권한을 요청했고, 이번 검증을 위해 허용했습니다. 시험 뒤 이 사이트의 권한은 Chrome의
`요청(기본값)`으로 되돌렸습니다.

- viewer의 “원격 Mac에 붙여넣기” 동작에서 ASCII, 한글과 줄바꿈이 포함된 샘플, 정확히
  8,192 ASCII 바이트 샘플은 각각 성공 알림을 표시했습니다.
- 8,193바이트 샘플은 “클립보드 텍스트가 비어 있거나 너무 깁니다.” 알림으로 거부됐습니다.
- “원격 Mac 클립보드 가져오기” 동작은 요청 알림을 표시했습니다. 호스트와 viewer가 같은
  Mac의 시스템 pasteboard를 공유하므로 호스트→브라우저 응답 내용은 독립적으로 대조하지
  못했습니다. 별도 클라이언트에서 응답 내용을 붙여넣어 확인하는 검증이 남아 있습니다.
- 사용자의 원래 PNG 클립보드 항목은 시험 전에 백업하고 시험 후 항목·표현 데이터의 바이트
  비교가 일치하도록 복구했습니다(1개 항목, 1개 표현, 1,951,960바이트).

이 시험은 로컬 Chrome 권한 UX와 viewer의 길이 제한 알림을 확인한 결과입니다. 원격 Mac과
브라우저가 서로 다른 장치일 때의 실제 왕복 콘텐츠는 검증하지 않았으므로 AD-020을 완료하지
않습니다.

## 실제 Mac 점검

1. macOS 14 이상 M2 이상에서 개발용 앱을 빌드·실행합니다. 화면 기록 권한 거부,
   허용, 권한 변경 후 재실행을 각각 확인합니다. 손쉬운 사용 권한 없이는 보기만
   가능하며 앱이 권한을 우회하지 않는지 확인합니다.
2. 내장/외장 디스플레이, Retina 배율, 음수 좌표를 갖는 디스플레이 배치를 각각
   선택하고 영상의 크기·좌표와 실제 클릭 위치를 대조합니다.
3. 하드웨어 인코더가 실제로 생성되는지 확인합니다. 소프트웨어 인코더로 조용히
   전환하거나 무조건 성공 메시지를 표시해서는 안 됩니다.
4. 외장 디스플레이가 없고 내장 패널이 꺼진 MacBook에서 캡처 가능한 화면을 제공하고,
   로그인된 세션·네트워크·캡처가 유지되는지 확인합니다. macOS가 잠자기 상태에 들어갈
   때 연결이 끊기는지도 별도로 기록합니다. 더미 플러그를 연결한 결과는 이 요구사항의
   통과 근거로 사용하지 않습니다.
5. Mac 로컬 제어 허용과 브라우저 제어 허용을 각각 껐다 켜고, 꺼진 상태에서
   마우스·키가 전달되지 않는지 확인합니다.
6. 드래그 중 브라우저 밖으로 이동, Alt/Shift/Cmd를 누른 채 탭 변경, 네트워크
   끊김, 원격 종료 후 눌린 키나 버튼이 남지 않는지 확인합니다.
7. 한글/영문 입력 소스, Command/Control, 스크롤 방향, 반복 입력, 키 조합을
   확인합니다. 브라우저가 가로채는 예약 단축키를 기록합니다.
8. 움직임이 많은 화면과 정지 문서에서 CPU/GPU 사용량과 전송량을 관찰합니다.
   메모리나 전송 큐가 계속 커지거나 오래된 프레임이 수초 뒤 나타나지 않는지 봅니다.
9. 공유 중지, 앱 종료, 잠자기/잠금, 모니터 분리, 서버 재시작을 시험합니다.
   이전 세션이 남아 원격 제어가 계속되지 않는지 확인합니다.

### AD-002 원격 입력 로컬 시험

2026-12-07 M2 MacBook Air (Mac14,2, macOS 27.2.1)에서 같은 Mac의 Chrome viewer를
loopback relay에 연결했습니다. AeroDesk 손쉬운 사용 권한과 호스트 제어 허용을 켜고,
시험 전용 빈 TextEdit 문서에만 입력을 보냈습니다.

- 영상의 정규화 좌표 `(0.25, 0.30)`에 `KeyA`를 보내 `a`가 입력되는 것을 확인했습니다.
- 좌표 `(0.115, 0.13)`을 클릭해 TextEdit의 볼드체 도구 상태가 `off→on`으로 바뀌는 것을
  확인하고 즉시 다시 껐습니다. 문서 서식은 원래 상태로 돌아왔습니다.
- Shift를 누른 채 `KeyA`를 보내 `A`가 입력된 직후 호스트에서 접속을 종료했습니다.
  viewer를 다시 연결하고 호스트 제어를 다시 허용한 뒤 `KeyA`를 보내자 소문자 `a`가
  입력되어 결과가 `Aa`가 됐습니다. 이는 연결 종료 뒤 Shift가 눌린 상태로 남지 않았음을
  확인합니다.

이 시험은 같은 Mac의 로컬 viewer와 TextEdit만 사용했습니다. 드래그·스크롤, 한글/IME,
입력 소스·키보드 배열, Command/Control 조합, 포커스 이탈, 마우스 버튼 해제,
예약 단축키, Windows/macOS 외부 클라이언트와 외부망은 확인하지 않았습니다. 시험 뒤
문서를 비우고 시험 파일을 휴지통으로 이동했으며, 호스트 접속·공유를 중지하고 제어 허용을
껐습니다. 이 결과만으로 AD-002를 완료 처리하지 않습니다.

#### 2026-12-07 Chrome 자동화 후속 시도

두 번째 같은 Mac 시험에서는 설치된 Chrome viewer와 빈 TextEdit 문서를
사용했습니다. 호스트 제어 스위치를 켠 뒤 viewer의 화면 전송을 확인했지만,
짧은 원격 문자 입력은 TextEdit에서 확인되지 않았습니다. 자동화 조작 중
호스트가 `Invalid or excessive control messages`를 표시하고 제어 스위치를
껐으며, 이어서 공유를 중지했습니다.

`internal/host/peer.go`는 문자열이 아닌 제어 메시지 또는 제한기가 거부한
메시지(초당 240개, burst 480개)에 이 문구를 보냅니다. 이번 시험에서는
수신 메시지 형식이나 속도를 기록하지 못했으므로 자동화 입력 폭주와 일반
입력 회귀를 구분할 수 없습니다. 제품 실패로 단정하지 않고, 입력 속도를
낮춘 단일 클릭·키 입력을 별도 클라이언트에서 재현할 때까지 결과를 미확정으로 둡니다.

## 성능 비교

주 기준은 **Windows RDP 수준의 입력 반응성과 화면 표시**입니다. AD-013에서
합격 기준을 정하고, AD-005에서 측정하며, AD-007에서 기준 미달 구간을 개선합니다.
현재 수치 기준과 실제 결과는 없습니다. 모든 인터넷 환경에서의 지연을 보장하지 않으며,
지원 조건과 측정 결과가 있는 범위에서만 성능을 설명합니다.

### 비교 조건과 합격 기준

동일한 Windows 또는 macOS 클라이언트에서 Windows 호스트의 RDP와 Mac 호스트의
AeroDesk를 비교합니다. 클라이언트 종류별로 결과를 나눕니다. RDP 호스트와 Mac은
OS와 하드웨어가 다르므로 모델, CPU/GPU, 부하, OS, 클라이언트 버전, RDP 코덱과
GPU 가속 설정을 기록합니다. 이 비교는 제품 사용 경험의 비교이며, 차이를 전부
프로토콜 때문이라고 해석하지 않습니다. 같은 Mac의 VNC/macOS 화면 공유는 보조
비교로 사용하고, 화면 공유의 표준/고성능 모드를 구분합니다.

클라이언트, 출력 해상도, 디스플레이 주사율, 화면 콘텐츠, 네트워크 제한과 시각
품질을 맞춥니다. 첫 기준은 현재 지원 목표인 1920×1080·60fps입니다. Retina
스케일링을 기록하고 4K는 별도 지원 검증 전까지 보장 범위에 넣지 않습니다.
한쪽의 글자 가독성을 크게 낮춰 지연이나 대역폭 목표를 통과시켜서는 안 됩니다.

측정 전에 아래 표를 채워 합격 기준을 고정합니다. 수치는 아직 확정하지 않았으며,
측정 후 유리한 값으로 기준을 바꾸지 않습니다. 특정 조건에서 실패하면 그 조건은
미달로 기록하거나 지원 범위를 명시적으로 수정합니다.

| 항목 | 확정할 기준 | 현재 상태 |
| --- | --- | --- |
| 지원 조건 | Windows/macOS 클라이언트, 1920×1080·60fps, 직접/UDP TURN/TCP TURN을 각각 기록. 기준 망은 RTT 20/80ms, 지터 ≤10ms, 손실 0/1%, 제한 대역폭 10Mbps | 확정 |
| 입력→표시 | 외부 촬영 기준 중앙값 ≤100ms, p95 ≤200ms. RDP 대비 차이 ≤30ms를 참고값으로 기록하며 촬영 오차 ±16.7ms를 별도 표기 | 확정(실측 전) |
| 화면 품질 | 동일 원본의 12px 이상 본문·색 텍스트를 판독 가능으로 유지하고, 작업별 동일 화질 설정의 스크린샷을 보존. 주관 판정은 두 명이 독립 기록 | 확정(실측 전) |
| 대역폭 | 정지/스크롤/동영상 각각 평균과 p95 수신 비트레이트를 기록. 동일 화질 RDP 대비 평균 +25% 이내를 참고 기준으로 사용 | 확정(실측 전) |
| 연속성 | 60초 구간의 표시 콜백 간격 p95 ≤50ms, 500ms 초과 공백 0회, 손실 후 표시 복구 ≤2초 | 확정(실측 전) |

아래 세 가지 작업을 각 60초 이상, 3회 반복합니다. 지연은 충분한 개별 입력
표본을 수집해 중앙값/p95와 표본 수를 기록하고, 반복별 편차와 원자료도 남깁니다.
첫 프레임 도착 시간은 연결 시작부터 따로 측정합니다.

- 정지된 코드/문서 화면: 작은 글자와 색 있는 텍스트 가독성, 유휴 전송량.
- 문서 스크롤/창 드래그: 입력 후 표시 지연, 프레임률, 손실 복구.
- 전체 화면 영상/애니메이션: 지속 전송량, 디코더 프레임 드롭, CPU/GPU.

| 지표 | 측정 방법 | 해석 주의 |
| --- | --- | --- |
| 네트워크 RTT | 데이터 채널 ping/pong 또는 ICE candidate pair RTT | 입력→화면 표시 전체 지연과 다름 |
| 입력→표시 지연 | 고속 카메라로 입력 장치와 클라이언트 화면 동시 촬영, 또는 동기화된 계측 | RTT만으로 계산하지 않음 |
| 수신 영상 비트레이트 | WebRTC `bytesReceived` 차이를 시간으로 나눔 | 암호화/프로토콜/입력 등의 전체 NIC 트래픽과 다름 |
| 디코딩·표시 빈도 | 디코딩 카운터와 `requestVideoFrameCallback`을 구분해 수집 | 수신/디코딩은 실제 표시가 아니며 콜백도 물리적 화면 표시 시점은 아님 |
| 총 전송량 | 양 끝 NIC 또는 라우터의 세션 트래픽 측정 | TURN 사용 시 VPS 양방향 과금도 확인 |
| 텍스트 가독성 | 동일한 작은 글꼴/색 텍스트 스크린샷 비교 | H.264 4:2:0 특성 반영 |

테스트마다 직접/TURN UDP/TURN TCP 경로, 제한 대역폭, RTT, 지터, 손실률을
기록합니다. RDP의 실제 UDP/TCP·게이트웨이 경로도 기록합니다. 서로 다른 우회
경로나 제한 조건의 결과를 동일 조건으로 합치지 않습니다. 통제된 망 시험과 실제
인터넷 시험을 구분합니다. "RDP와 동등", "VNC보다 빠름", "몇 ms", "몇 % 절감"은
해당 조건의 측정과 판정 후에만 적습니다.

### 구간별 지연 계측 계획 — 부분 구현

입력 식별자와 프레임 식별자를 연결하는 시험 화면을 준비하고, 클라이언트 입력,
호스트 입력 수신/적용, 캡처 시점, 인코딩 입출력, 전송 큐 입출력, 클라이언트
수신·디코딩·표시 콜백을 가능한 범위에서 기록합니다. 호스트의 캡처 PTS와
콜백 수신 시점을 구분합니다. 계측할 수 없는 브라우저 내부 구간은 추정/미계측으로
표시하며, 서로 다른 장비의 단조 시계 값을 그대로 빼지 않습니다. 시계 동기화의
오차를 기록하고 고속 카메라 등 외부 측정으로 실제 입력→표시 지연을 대조합니다.

브라우저는 `window.__aerodeskDiagnostics()`로 원자료 JSON을 노출합니다. 입력·키·휠
메시지에는 안전한 표본 ID가 붙고 호스트가 데이터 채널 수신 시 `input-ack`를 반환합니다.
브라우저는 이 왕복 구간, `inbound-rtp` 누적 카운터, ICE candidate pair, 그리고
`requestVideoFrameCallback` 표시 콜백을 같은 단조 시계로 기록합니다. `input-ack`는
입력 수신까지이지 표시까지가 아닙니다. `expectedDisplayTime`과 콜백 시각도 물리적
패널 광자 시각이 아니므로 전체 입력→표시는 고속 카메라 촬영으로 대조해야 합니다.
viewer 입력 지연의 p50과 p95는 nearest-rank 방법으로 계산하며, 이는 Swift 호스트 요약과
같은 방식입니다. 입력 ack 상관 Map은 4,096개로 제한하며, 한도를 넘으면
가장 오래된 미응답 표본을 버려 입력→호스트 수신 표본에서 제외합니다. 프레임 표시 상관 Map은
256개로 제한합니다. 이 경계는 계측 메모리를 제한하며 응답이 관측되지 않은 입력의 지연값을
추정하지 않습니다.
Swift 캡처 출력부터 pipe와 Go 전송 큐까지 프레임 ID를 전달하고 Go의 `frame-sent`
이벤트에 기록합니다. 이벤트의 `queueWaitNs`는 Go 큐 삽입부터 dequeue까지,
`trackWriteCallNs`는 Pion `TrackLocalStaticSample.WriteSample` 호출의 동기 실행 시간을
나타냅니다. 이는 실제 네트워크 송신·도착 또는 브라우저 표시 시간이 아닙니다.
`sentAtUnixNs`는 호스트 wall clock 값이며 브라우저의 `performance.now()`와 직접
차감하지 않습니다. Swift 호스트는 이 이벤트의 duration을 받아 최근 256개 표본의
p50/p95를 1초마다 unified log의 `io.aerodesk.host` / `host-frame-timing`에 기록합니다.
브라우저가 `requestVideoFrameCallback`에서 RTP timestamp를 제공하면 각 네 번째 콜백의
timestamp를 호스트로 보내고, Pion RTP writer에서 관측한 timestamp→frame ID 대응을
확인한 뒤 응답을 받습니다. `window.__aerodeskDiagnostics()`의 해당 `video-frame` 표본에
`frameId`와 `rtpTimestamp`가 함께 있어 브라우저 표시 콜백과 호스트 프레임을 대조할 수
있습니다. 최근 timestamp 대응 표는 1024개로 제한합니다.
호스트의 `displayAckRoundTripNs`는 첫 RTP writer 호출부터 브라우저 표시 콜백을 거쳐
telemetry 응답이 호스트에 돌아올 때까지입니다. 이 값은 영상 방향 전송, 브라우저 처리·
compositor callback, 역방향 데이터 채널을 포함한 왕복값이지 단방향 표시 지연이 아닙니다.
서로 다른 장비의 시계 값을 빼지 않습니다.
로컬 조회 예시는 `/usr/bin/log show --style compact --info --last 5m --predicate 'subsystem == "io.aerodesk.host" AND category == "host-frame-timing"'`입니다.
2026-12-04 최신 앱 빌드의 실앱 smoke test에서 실제 Mac 화면을 캡처하고 loopback relay를
통해 Chrome viewer를 연결한 상태로 Pion `WriteSample` 호출을 계측했습니다. 연속 12개
unified log 요약을 확인했고, 각 요약은 256개 표본을 포함했습니다. queue p50/p95 범위는
23.6–25.5 µs / 91.6–220.0 µs, Pion
`WriteSample` 호출 p50/p95 범위는 0.521–0.804 ms / 1.829–2.369 ms였습니다.
시험 조건은 M2 Mac14,2·macOS 27.2.1·화면 1470×956·같은 Mac의 loopback 연결입니다.
이 결과는 새 로그 경로가 실제 프레임 이벤트를 받는지 확인한 smoke test이며, 성능 기준
통과나 외부망·RDP 결과를 뜻하지 않습니다. 브라우저 디코딩·표시 프레임은 이 시험에서
확인하지 않았고, 원격 입력도 보내지 않았습니다.
후속 구현은 ScreenCaptureKit이 완성된 화면 버퍼를 전달한 시점부터 VideoToolbox 출력
콜백까지의 `captureToEncodeCallbackNs`, 인코더 제출 직전부터 출력 콜백까지의
`encodeCallbackLatencyNs`를 같은 호스트 단조 시계로 기록합니다. 후자는 VideoToolbox의
순수 하드웨어 실행 시간으로 단정하지 않으며 비동기 완료와 콜백 스케줄링을 포함합니다.
키프레임 요청으로 오래된 버퍼를 다시 인코딩할 때는 캡처 duration을 생략해 정지 화면의
대기 시간을 캡처 구간 지연으로 섞지 않습니다.
이 두 새 값은 로컬 Go race 테스트, 정적 검사, macOS 앱 빌드에서 확인했지만 실앱 이벤트
로그에서는 아직 관찰하지 못했습니다. 고정 경로 검증 앱에 Screen Recording을 켠 뒤에도
`CGPreflightScreenCaptureAccess`가 거부를 반환해 새 빌드 런타임 smoke test를 중단했습니다.
시스템 설정 토글은 켜져 있었으며 원인은 확정하지 않았습니다.

이는 호스트 프로세스의 진단용이며 브라우저 표시 프레임과 자동으로 동일하다고 간주하지
않습니다. RTP timestamp 매핑은 transport frame과 compositor callback 사이의 식별 상관만
보여줍니다. 콜백은 물리 패널의 광자 시각이 아니며, ScreenCaptureKit 원본 PTS와 외부 촬영에
의한 전체 지연 대조는 아직 미완료입니다.

계측 자체의 부하, 큐 길이와 대기 시간, 드롭 수, 재전송·손실, 실제 하드웨어
인코더 사용을 함께 기록합니다. `queueDepth = 3`은 큐 용량이지 고정된 3프레임
지연이 아닙니다. 압축 데이터 복사나 사용자 공간 실행을 측정 없이 주 병목으로
단정하지 않습니다. 목표 FPS와 네트워크 RTT만으로 RDP 수준의 반응성을 판정하지 않습니다.

## 배포 검증의 경계

### 세션 복구 검증

브라우저는 연결이 이미 성립한 뒤 끊기면 이전 PeerConnection을 재사용하지 않고,
새 WebSocket 인증과 새 `ready` 메시지의 ICE/TURN 설정으로 최대 3회 재협상합니다.
백오프는 1초·2초·4초이며 이후 사용자에게 실패를 표시합니다. 일반 browser room viewer는
relay candidate 사용 시 TURN 만료 전에 이 재접속 경로로 새 자격 증명을 받을 수 있습니다.
이는 무중단 갱신이나 실제 12시간 만료 전후 검증의 증거가 아닙니다. paired native session은
서명된 authorization 만료 갱신을 포함하지 않습니다. AD-006에서 실제 자격 증명 만료,
외부 네트워크 전환과 장시간 동작은 여전히 미검증입니다.

로컬에서 성공한 WebRTC는 인터넷 NAT 통과를 증명하지 않습니다. TURN 자격 증명
발급 테스트만으로 coturn이 실제 패킷을 전달했다고 볼 수도 없습니다. 실제 배포에서
`relay` candidate가 선택된 연결의 영상과 입력까지 확인한 후 TURN 경유 성공으로
기록합니다. CI의 macOS 빌드는 GUI 권한 승인과 실제 사람이 조작하는 데스크톱
환경을 대체하지 않습니다.

## AD-036 다중 화면 합성 검증 — 실디스플레이 미검증

2026-12-10 Cloud Linux에서 아래를 실행했습니다.

- `/tmp/aerodesk-go/bin/go vet ./...`
- `/tmp/aerodesk-go/bin/go test -race ./...`
- `npm --prefix web test` (21개 통과)
- `npm run test:e2e` (direct local WebRTC, host 후보)
- `E2E_TURN=1 npm run test:e2e` (강제 local TURN, 양쪽 relay 후보)

통합 시험은 합성 H.264 두 track을 동시에 송출하고, 화면 목록에서 두 번째 slot을 제거·복원해도
같은 PeerConnection과 미리 협상한 transceiver가 유지되는지 확인합니다. 두 화면별 resize와
pointer 입력이 각 screen index로 도착하고, 브라우저의 표시 callback RTP timestamp가 올바른
screen/frame ID에 연결되는지도 확인합니다. Go native viewer 시험은 screen index가 붙은 두 frame과
screen metadata packet을 검증하고, Windows viewer의 fake DOM/data-channel 시험은 화면 목록 변경,
resize, 두 번째 화면 입력 전달을 확인합니다.

PR [#91](https://github.com/zxcv859500/Aerodesk/pull/91)의 최신 head
`29ed8e482cc7254b09249bc93b873f677365ffc1`에 대해 Actions
[run 500](https://github.com/zxcv859500/Aerodesk/actions/runs/48519198510)의 Linux,
macOS, Windows 세 job이 모두 통과했습니다. Linux는 엔진·웹 검사와 direct/TURN E2E를,
Windows는 viewer UI/accessibility 검사, win-x64 publish와 direct/TURN E2E를,
macOS는 Swift 앱 및 테스트 대상 빌드, identity/session 검사, Apple Silicon 앱 빌드와
direct/TURN E2E를 확인했습니다. 독립 리뷰의 수정 후 재검토에서 실행 가능한 남은 발견 사항은
[없음](https://github.com/zxcv859500/Aerodesk/pull/91#issuecomment-7582126421)이 확인됐습니다.
PR은 squash merge됐으며 merge commit
`fe4c12bd4a5282d21a4e50f1950d5d8a89ef2974`가 `origin/main`과 일치하는 것을 확인했습니다.

제한: 여기서 사용한 화면은 합성 H.264이며 macOS의 ScreenCaptureKit이나 Windows WebView2 실제
호스트·입력 장치가 아닙니다. 외장 모니터, 실제 Retina scaling, 화면 분리/재연결, OS 권한,
실제 입력 효과는 검증하지 않았으므로 AD-036은 TODO에서 미완료 상태로 둡니다.

## AD-037 호스트 오디오 가상 검증 — 기기 캡처·출력 미검증

2026-12-10 Cloud Linux에서 아래 검증을 실행했습니다.

- `go vet ./...`
- `go test -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./...`
- `npm --prefix web test` (Windows viewer 포함 21개 통과)
- `node --check web/app.js && node --check web/windows-viewer.js && node --check scripts/e2e.mjs`
- `npm run test:e2e` (합성 audio/video, direct host ICE 후보)
- `E2E_TURN=1 npm run test:e2e` (강제 local TURN, 양쪽 relay 후보)

Go 시험은 48 kHz stereo PCM 20 ms frame 검증, Opus encode/decode와 packet-loss concealment,
손실 RTP sequence·wrap·duplicate·late packet 동작, host audio queue 상한 및 reconnect 중
동시 audio enqueue가 오래된 프레임을 남기지 않는지 확인합니다. 연결 generation은 mute/disconnect
전환 때 인코딩 중인 프레임을 폐기하며, mock RTP write를 정체시킨 상태에서도 상태 변경이 잠금에
갇히지 않는지 단위 시험으로 확인합니다. Pion v4.2.29의 `PeerConnection.Close()` 자체는 transceiver와
track을 unbind한 뒤 SCTP·DTLS transport를 중단하고 마지막에 ICE transport를 닫습니다. AeroDesk는
PeerConnection 종료 전에 ICE transport를 먼저 중단해 막힌 RTP send가 공유 전송 경로에서 풀리게 합니다.
기본 `TrackLocalStaticSample`은 동기 RTP write 동안
binding read lock을 보유하므로, AeroDesk는 Opus track의 codec negotiation은 Pion에 맡기고 RTP packetize/send는
binding snapshot을 만든 뒤 lock을 놓고 수행합니다. `Unbind`는 잠깐 binding lock을 사용하므로 정체된 network
write를 기다리지 않습니다. 시험은 fake `TrackLocalWriter`의 RTP send를 정체시킨 채 이 track의 `Unbind`가
반환하는지, 그리고 가짜 ICE 중단 동작이 대기 중인 RTP writer를 푼 뒤에만 PeerConnection 종료를 호출하는지 확인합니다.
실제 SRTP/ICE backpressure에서 `PeerConnection.Close()`가 공유 socket write를 해제하는 통합 시험은 하지 않았습니다.
이미 WriteSample에 진입한 RTP 패킷 하나는 mute/disconnect 전환과 동시에
완료될 수 있습니다. 브라우저 E2E는
합성 440 Hz PCM이 Opus RTP를 거쳐 viewer에 도착하고 Web Audio analyser에서 신호가 관측되는지,
audio/video track이 같은 WebRTC stream ID를 쓰는지, viewer의 초기 mute와 local/host mute 동작,
측정용 Web Audio 경로가 zero-gain 처리되어 viewer의 video-element mute 경로를 우회하지 않는지,
host mute 시 실제 RTP audio가 silence로 바뀌고 host unmute 뒤 tone이 돌아오는지, viewer disconnect 및
signaling 복구 뒤의 audio packet 수신을 확인합니다. 강제 TURN 시험은 candidate pair가
모두 relay인지도 확인합니다. 이 검증은 합성 입력·로컬 네트워크만 사용합니다.

`opus-go`는 C-to-Go 변환 코드가 `uintptr` offset으로 내부 메모리를 접근하므로 Go `checkptr`가
이 패턴을 잘못 거부합니다. race detector는 유지하고 `checkptr`만 해당 모듈 패키지에 한정해 끕니다.
프로젝트 패키지와 나머지 dependency에는 기본 checkptr와 race instrumentation이 적용됩니다.

macOS host는 opt-in 시 ScreenCaptureKit `.audio` output을 48 kHz stereo PCM으로 변환하고 Go helper로
전달하도록 구현했습니다. native macOS viewer는 Opus decode 후 AVAudioEngine에 PCM을 전달하도록 구현했습니다.
이번 Cloud Linux 환경에서는 macOS SDK/ScreenCaptureKit/AVFoundation 빌드와 실행, 권한 승인, 실제 시스템
출력 캡처·재생 지연을 확인하지 않았습니다. Windows WebView는 JavaScript fake DOM/data-channel 시험만
실행했으며 실제 WebView2 audio output도 확인하지 않았습니다. 따라서 AD-037은 TODO에서 미완료로 둡니다.

## AD-038 macOS·Windows 설치 패키지 가상 검증

2026-12-10 Cloud Linux에서 Go 전체 race test와 `go vet`, Windows amd64 교차 빌드, viewer 단위 시험
21개, macOS 패키징 셸 스크립트 구문, CI workflow YAML parse, `git diff --check`를 통과했습니다.
이 환경에는 macOS, Windows, PowerShell, .NET SDK가 없어 OS별 패키지를 직접 만들거나 설치하지 않았습니다.

macOS CI는 Apple Silicon 앱을 DMG로 묶고, 디스크 이미지를 read-only로 mount해 bundle identifier,
ad-hoc code signature, arm64 executable/helper와 notices를 검사합니다. 임시 사용자 디렉터리에 앱을
복사·교체·제거하고 pairing 파일 및 격리된 Keychain에 넣은 identity 값을 보존하는지 검사합니다.
호스팅 macOS runner가 headless Intel이므로 arm64 SwiftUI 앱의 GUI 실행은 검사하지 않습니다.

Windows CI는 self-contained win-x64 publish 산출물로 Inno Setup 설치 파일을 만들고, 임시 사용자 계정의
AppData와 Windows Credential Manager identity 값을 준비합니다. hosted image에 기본 설치된 WebView2 Runtime의
공식 EdgeUpdate Client 등록 키를 제거해 Microsoft가 문서화한 미설치 상태를 만든 뒤 무인 설치를 실행합니다.
setup log에서 bootstrapper 실행·Runtime 재등록·update 시 bootstrapper 생략을 확인하고,
앱·helper·모든 WebView 자산과 notices가 있는지, 실제 WebView2
페이지 초기화가 완료되는지 검사합니다. 같은 설치 파일을 재실행해 update 시 기존 Runtime bootstrapper를
건너뛰는 로그와 pairing 파일·identity 보존을 확인하고, 제거 후 실행 파일만 없어지는지 검사합니다.
Microsoft는 64-bit Windows의 machine/current-user Runtime 탐지 경로를 [배포 문서](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution#detect-if-a-webview2-runtime-is-already-installed)에 정의합니다.
설치 코드에서 bootstrapper의 재시작 필요 응답 `3010`은 `NeedsRestart`로 전달하도록 처리했지만, CI smoke는
이 exit code를 강제로 주입하지 않습니다. 해당 분기는 소스 리뷰 대상이며 실행 검증 결과로 주장하지 않습니다.

2026-12-10 PR [#93](https://github.com/zxcv859500/Aerodesk/pull/93)의 최종 head
`e6ae7bc0fbc00b61036c61f940e05b43047698a2`에서 Actions run
[#516](https://github.com/zxcv859500/Aerodesk/actions/runs/48571028217)의 Linux·Windows·macOS job이
모두 성공했습니다. 수동 배포 run [#518](https://github.com/zxcv859500/Aerodesk/actions/runs/48573258805)도
세 job 모두 성공했고 `AeroDesk-windows-x64-installer` 및 `AeroDesk-macos-arm64-installer` artifact를
생성했습니다. artifact는 하루 동안 보관됩니다. Cloud shell에서 `gh run download`는 artifact 저장소의
서명된 redirect URL에서 HTTP 403을 반환해 로컬 archive를 열어보지 못했습니다. 설치 산출물의 파일·수명주기
검증은 CI runner 내부의 Windows/macOS lifecycle 검사에서 통과한 범위로만 기록합니다.

headless Intel macOS runner에서 arm64 SwiftUI 앱 GUI launch는 제외했습니다. WebView2 bootstrapper의
재시작 코드 `3010`은 Inno Setup 코드가 `NeedsRestart`로 전달하는 것을 확인했지만 CI smoke에서 이 응답을
강제로 주입하지 않았습니다. 현재 패키지는 서명되지 않은 미리보기용이므로 SmartScreen/Gatekeeper 통과나
일반 배포 신뢰는 검사하지 않으며 AD-008에 남깁니다.

## AD-008 서명 workflow 정적 검증 (2026-12-11)

`.github/workflows/signed-distribution.yml`에 수동 서명 경로를 추가했습니다. 실행은 `main`에 포함된
`vMAJOR.MINOR.PATCH` tag만 허용하고, source build job에는 signing secret을 전달하지 않습니다. 서명 job은
`distribution-signing` Environment에서만 인증서와 notarization API key를 읽도록 했습니다.

2026-12-11 후속 점검에서 macOS·Windows sign job이 dispatch 때의 `github.sha`가 아닌
`needs.validate-source.outputs.commit`을 checkout하도록 수정했습니다. YAML 구조 검사에서 두 build job과 두 sign job의
checkout ref가 모두 검증된 source commit을 사용하는지 확인했습니다. 이렇게 해야 이전 version tag의 artifact를 서명할 때
검증 스크립트와 lifecycle harness도 같은 tag의 source를 사용합니다. workflow 실행 정의는 여전히 `main`에서 로드됩니다.

PyYAML 6.0.3으로 workflow 구조를 파싱하고 manual trigger, 다섯 job의 의존 관계, signing Environment와
secret 사용 경계, 네 checkout ref의 source commit pin을 검사했습니다. Linux/macOS `run` 블록에 `bash -n`을 적용했고
`git diff --check`도 통과했습니다.
이번 Cloud executor에는 macOS `codesign`/`notarytool`과 Windows PowerShell/Authenticode 인증서가 없어 signed
workflow를 실행하지 않았습니다. 서명된 산출물·notarization ticket·Gatekeeper/SmartScreen 신뢰 또는 clean
Windows 설치 시험 결과는 아직 없으며 AD-008은 미완료입니다.


## AD-033 Accessibility 5 headless approval contract (2026-12-11)

`SessionApprovalContractTests.testApprovalControlRemainsAccessibleAndOperableAtAccessibility5` applies SwiftUI's
`.dynamicTypeSize(.accessibility5)` value and inspects the approval controls with ViewInspector. It checks their
accessible names and hints, taps the approval action, and waits for the injected decision handler to return an
approval and for the approved grant to reach the host callback. macOS 15 hosted CI run [#48702577299](https://github.com/zxcv859500/Aerodesk/actions/runs/48702577299)
passed the existing Swift tests, this new headless contract test, Apple Silicon app packaging, and DMG lifecycle. Linux,
Windows, and release-asset checksum jobs also passed. The run tested code head
`839048a5a313b768f53e60f67f8e272db6efd14b`.

This is a SwiftUI value/action contract test. ViewInspector does not render the accessibility-sized layout or exercise
AppKit's accessibility tree, actual keyboard events, VoiceOver, permissions, or a physical Mac. Those behaviors remain
unverified; AD-033 stays open.

The final PR head `ae1a605dd758c1cdc6e46dabf367c9225fab94a4` passed all Linux, Windows, and macOS checks in PR run
[#48705491406](https://github.com/zxcv859500/Aerodesk/actions/runs/48705491406). Three independent review rounds corrected
the injected-handler wording and narrowed the test name to the approval action; the third review found no actionable
issues ([round 1](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608548240),
[round 2](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608661205),
[round 3](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608709254)). PR [#100](https://github.com/zxcv859500/Aerodesk/pull/100)
was squash-merged as `0cf4a337e03d1804327944a1298ad507b8532dcd`; GitHub reports it merged and `origin/main` contains the same
SHA. The feature branch was deleted. AD-033 stays open because actual macOS accessibility, keyboard, VoiceOver,
permissions, and physical-device behavior remain unverified.

## AD-040 저장소 비밀정보 및 공급망 보안 점검 (2026-12-17)

Gitleaks 8.30.1 scanned the current source tree and all refs (five remote branches and one named tag). The updated current
tree has no findings. The all-ref history scan reports four heuristic matches across three patterns: an old deterministic
local-only Keychain smoke-test identity value in two commits, a deterministic relay test key, and a Swift property
declaration whose identifier resembled a credential. None was a production credential. The Keychain smoke test now
generates fresh values with `openssl rand`; the relay fixture builds its test key at runtime, and the Swift property is
named `signer`. Historical commits retain the original fixtures; no credential rotation was needed for them.

The sensitive-filename review found only `deploy/.env.example`, which contains placeholders and documentation-only sample
network values. No private key, certificate, service-account file, or populated environment file was found in the local
checkout. The repository ignore rules exclude `.env` files and common private-key/certificate extensions while allowing
the example file.

The Go module review found OSV advisories in `golang.org/x/crypto`, `golang.org/x/net`, and `golang.org/x/sys` at their
previous versions. These were updated to `v0.62.0`, `v0.65.0`, and `v0.51.0`; the module now requires Go 1.27.5.
After the updates, the OSV query covered 28 module versions with zero advisories, and `govulncheck ./...` reported no
reachable vulnerabilities. `npm audit` reported zero vulnerabilities. Dependabot now checks GitHub Actions, Docker,
Go modules, npm, NuGet, and Swift weekly. GitHub Actions use verified full commit SHAs; the Go, distroless, Caddy, and
Coturn images use verified manifest digests.

The workflow and deployment review confirmed read-only default CI permissions, narrowly scoped release-write permission,
and signing secrets isolated to the distribution-signing environment. The Windows installer pipeline verifies the
Microsoft signer for the evergreen WebView2 bootstrapper and pins the official Inno Setup 7.1.1 installer by SHA-256.
The E2E pipeline now reads checked-in synthetic H.264 fixtures instead of installing FFmpeg from mutable Linux, macOS,
or Windows package feeds. Compose binds the relay's published port to loopback and runs the relay read-only without
Linux capabilities. These are configuration inspections; this audit did not run a public deployment, rotate deployed
credentials, or execute Docker image builds.

Quota-free checks completed on Cloud Linux:

- `go test -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./...`, `go vet ./...`, `go build -trimpath ./...`, and `go mod tidy -diff` passed.
- `npm --prefix web test` passed 26/26 tests; `npm audit` reported zero vulnerabilities.
- After replacing runtime FFmpeg generation with checked-in fixtures, `npm run test:e2e` passed the direct host-candidate path and decoded 195 1280×720 frames; `E2E_TURN=1 npm run test:e2e` passed the relay-candidate path and decoded 160 frames, including TURN credential renewal and reconnect checks.
- Gitleaks current-tree scan reported no findings. Bash and Node syntax checks and workflow/Compose YAML parsing passed.
- Gosec reported 14 matches, all reviewed as bounded casts, intended PCM signed-bit reinterpretation, the standard
  HMAC-SHA1 required by TURN REST credentials, operator-configured local state paths with file-type/permission checks,
  or ignored close errors while returning the primary failure. No exploitable issue was identified from those matches.

The Linux audit could not exercise macOS Keychain automation or Windows/.NET package behavior. No GitHub Actions status
checks were run as part of this local audit. The public Git history also contains an author's personal email in commit
metadata; it is not a source credential. Removing it requires rewriting shared history and force-pushing, so that
separate decision is tracked as AD-041 and remains open.

PR [#111](https://github.com/zxcv859500/Aerodesk/pull/111) was reviewed at head `a2263e572324ba4bd5ae65fe27b2462d2b297ab4`. Independent review found no actionable findings ([review round 3](https://github.com/zxcv859500/Aerodesk/pull/111#issuecomment-7793809208)); there were no unresolved inline threads. GitHub Actions run [49966033282](https://github.com/zxcv859500/Aerodesk/actions/runs/49966033282) passed its Linux, macOS, and Windows jobs; release-only jobs were skipped for the pull request. GitHub reports the PR merged as `07afe24ebada6b92986a0e2e4c173702c2768fd8`, and the fetched `origin/main` points to that same merge commit. The final CI result was recorded in [the PR conversation](https://github.com/zxcv859500/Aerodesk/pull/111#issuecomment-7793948465).
