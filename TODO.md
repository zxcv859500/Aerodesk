# AeroDesk 남은 작업

이 파일을 작업 상태 관리의 기준으로 사용합니다. 대상은 **M2 이상·macOS 14 이상
호스트**, **Windows/macOS 클라이언트**, **인터넷 원격 연결**입니다.
UI는 Microsoft Remote Desktop처럼 PC 목록과 원격 세션을 분리하는 방향을 유지합니다.
성능 목표는 **정의된 시험 조건에서 Windows RDP 수준의 입력 반응성과 화면 표시**입니다.
동등한 가독성과 전송량도 함께 비교합니다. 현재는 실측 전이므로 달성을 보장하지 않습니다.

구현 기준 커밋: [`701a469`](https://github.com/zxcv859500/Aerodesk/commit/701a4690ac76b3908dd7b01ee4133fd3339cc5a0).
2026-12-10 사용자 지침: 실기기 시험은 계획하지 않습니다. 실기기·외부 환경에서만 확인할 수 있는
기준은 미검증으로 남겨 완료 처리하지 않되, 가상 소프트웨어 검증과 구현은 계속 진행합니다.
실기기 검증 대기 상태는 다음 가상 작업을 막지 않습니다.

## 관리 규칙

- 상태는 `대기`, `진행 중`, `검증 대기`, `외부 환경 필요`, `완료`로 기록합니다.
- 작업을 시작하거나 상태가 바뀌면 해당 항목을 갱신합니다. ID는 재사용하지 않습니다.
- 체크박스는 완료 기준을 실제로 확인한 뒤 체크하고, 결과 문서·커밋·CI 링크를 남깁니다.
- 소스 구현, 빌드 성공, 합성 영상 시험, 실제 Mac/외부망 검증을 서로 구분합니다.
- 실패하거나 막힌 작업은 재현 조건과 필요한 환경을 적습니다. 인증 키와 접속 토큰은 기록하지 않습니다.
- 아래 선택 항목은 범위가 확정되기 전까지 진행 중으로 바꾸지 않습니다.

## Windows RDP 기능 동등성 기준

전체 비교 목록은 [RDP 기능 동등성 기준](docs/rdp-feature-parity.md)에 고정합니다.
기능별로 `지원`, `부분 지원`, `미지원`, `범위 결정 필요`, `외부 검증 필요`를
구분하며, 모든 목록을 작성했다고 해서 RDP와 완전히 동일하다고 판정하지 않습니다.
기능·성능·보안·운영의 최종 판정은 각 작업 ID의 근거와 외부 시험 결과로 결정합니다.

## P0 — 실제 사용을 위해 먼저 확인

- [x] **AD-019 · Windows RDP 기능 동등성 기준 목록 — 완료**
  - 구현: 그래픽/텍스트, 해상도/다중 화면, 입력/IME, 클립보드, 오디오,
    파일·드라이브·장치 리디렉션, 전송 경로, 인증, 세션 복구, 관리·감사,
    접근성, 배포·운영을 RDP와 AeroDesk 상태로 분해했습니다.
  - 완료 기준: [기능 동등성 기준](docs/rdp-feature-parity.md)의 각 행에 작업 ID,
    현재 상태, 구현 또는 외부 검증 조건이 있고 TODO의 후속 작업과 연결됩니다.
  - 현재 상태: 문서의 모든 비교 행에 작업 ID와 후속 판정 조건이 연결되어 있고,
    기능 목록 작성 자체를 검토했습니다. 각 기능의 구현·실기기·RDP 비교 결과는
    연결된 후속 작업에서 별도로 완료 판정합니다.

- [x] **AD-026 · 임시 Cloud 가상 소프트웨어 검증 게이트 — 완료**
  - 목적: 실기기 검증을 반복하는 대신, 당분간 코드 변경의 개발 회귀를 Cloud Linux 가상
    환경에서 먼저 검사합니다. 이 게이트는 Mac/Windows 네이티브 API·권한·하드웨어나
    외부 네트워크의 증거를 대신하지 않습니다.
  - 완료 기준: Cloud Linux에서 Go race 테스트·vet·실행 파일 빌드를 실행하고, 합성 H.264를
    실제 Go 엔진·로컬 릴레이·Playwright 브라우저에 직접 연결과 강제 TURN 경유로 보내
    프레임 디코딩·입력 처리·수동 재접속을 확인합니다. 범위와 제외 항목을 검증 문서에 남깁니다.
  - 결과 (2026-12-07, `406dddb7c5bf7e3766a355ad76c2b812dc9158af`): Docker
    `golang:1.27-bookworm`에서 `go test -race ./...`, `go vet ./...`, 두 바이너리 빌드가
    통과했습니다. 직접 E2E는 `host/host` 후보 경로에서 640×360 합성 영상 60프레임,
    강제 TURN E2E는 `relay/relay` 경로에서 61프레임을 디코딩했습니다. 두 실행 모두
    WebRTC 프레임 ID 상관, 보기 전용 기본값, 키보드·포인터·휠, 포커스 이탈 시 입력 해제,
    수동 연결 해제·재접속, 모바일 레이아웃, JS 런타임 오류 부재를 확인했습니다.
  - 검증 범위와 최신 재실행 기록: [Cloud 가상 검증](docs/validation.md#cloud-docker-가상-기기-경로-2026-12-07).
    AD-001·AD-002·AD-004·AD-013·AD-005의 실제 기기·권한·외부망·RDP 완료 기준은
    이 작업으로 닫지 않습니다.
  - 병합 근거: PR [#40](https://github.com/zxcv859500/Aerodesk/pull/40)의 head
    `5fc490fd4975ea4c67ccfa4223927285ab4f1ceb`에서 독립 리뷰 결과 발견 사항 없음을
    확인했습니다. GitHub Actions run
    [47807246756](https://github.com/zxcv859500/Aerodesk/actions/runs/47807246756)의
    Linux·macOS·Windows job이 모두 성공했습니다. PR은 squash merge commit
    `263ef4d3ea9f71200c2bfe0c1d472ff9c02de19d`로 병합됐고 같은 SHA를 `origin/main`에서
    확인했습니다.

- [ ] **AD-013 · RDP 비교 기준과 구간별 지연 계측 — 진행 중**
  - 완료 기준: 지원 해상도·네트워크 조건, RDP 호스트/클라이언트 구성,
    입력→표시 중앙값/p95·가독성·대역폭의 합격 기준을 수치로 확정합니다.
    프레임/입력 식별자와 캡처·인코딩·송수신·디코딩·표시 계측을 연결하고,
    서로 다른 시계와 브라우저 계측의 한계를 명시합니다. 외부 촬영으로 전체 지연을 대조합니다.
  - 현재 상태: [비교·계측 계획](docs/validation.md#성능-비교)의 지원 조건·수치
    기준을 확정했습니다. 브라우저 원자료 계측(입력 표본 ID/호스트 수신 확인,
    WebRTC 수신 통계, 표시 콜백, ICE 경로)을 구현하고 단위 테스트했습니다.
    호스트 캡처 출력→pipe→Go 전송 큐까지 프레임 ID 전달과 `frame-sent` 기록을
    추가했습니다. 2026-12-04 로컬 계측 보강에서 Go 큐 대기 시간과 Pion
    `WriteSample` 호출 시간을 같은 `frame-sent` 이벤트에 추가했습니다. Swift 호스트는 최근
    256개 표본의 p50/p95를 1초마다 unified log에 기록합니다. Go 테스트에서 큐 타임스탬프와
    이벤트 필드를 확인했고 macOS 빌드로 Swift 변경을 검증합니다. 2026-12-04 최신 앱 빌드에서
    Screen Recording·Accessibility 권한을 새 빌드에 재등록한 뒤, M2 Mac14,2·macOS 27.2.1의
    실제 1470×956 화면을 캡처하고 Chrome loopback viewer를 연결한 상태에서 Pion
    `WriteSample` 호출을 계측했습니다. unified log에서 연속 12개 요약을 확인했고 각각
    256개 표본을 포함했습니다. 브라우저 디코딩·표시 프레임은 따로 확인하지 않았습니다.
    queue p50은 23.6–25.5 µs, p95는 91.6–220.0 µs였고 Pion `WriteSample` 호출 p50은
    0.521–0.804 ms, p95는 1.829–2.369 ms였습니다. 이는 새 로그 경로의 로컬 실앱 smoke test이며
    종단 간 지연 또는 RDP 성능 판정은 아닙니다. 실제 입력은 보내지 않았습니다.
    2026-12-05 후속 구현은 화면 캡처 콜백에서 VideoToolbox 출력 콜백까지,
    인코더 제출부터 출력 콜백까지의 호스트 단조 시계 duration을 내부 pipe와
    `frame-sent` 이벤트에 추가했습니다. Go race 테스트, `go vet`, `git diff --check`,
    `./scripts/build-macos.sh`, 직접 `npm run test:e2e` (58 decoded frames),
    강제 로컬 TURN `E2E_TURN=1 npm run test:e2e` (60 decoded frames)는 통과했습니다.
    CI 최초 실패 원인은 테스트 하네스가 새 28-byte 내부 frame header가 아닌 이전 12-byte
    header를 전송한 것이었고, 하네스를 고친 뒤 두 경로를 로컬에서 통과시켰습니다.
    새 필드의 실앱 로그 smoke test는 아직
    확인하지 못했습니다. 고정 경로 검증 앱의 Screen Recording 설정 토글은 켜져 있지만
    앱의 `CGPreflightScreenCaptureAccess`는 거부를 반환했고 원인은 확정하지 않았습니다.
    ScreenCaptureKit 원본 PTS, 브라우저 표시 프레임 ID 연결, 외부 촬영에 의한 전체 지연
    대조와 RDP 실측은 미완료입니다.
    2026-12-06 추가 구현은 Pion RTP writer의 실제 RTP timestamp와 프레임 ID를 최근
    1024개까지 상관시키고, Chrome `requestVideoFrameCallback`에서 RTP timestamp가
    제공되는 경우 브라우저 표시 표본에 호스트 frame ID를 붙입니다. telemetry는 네 콜백마다
    한 번만 보내며 영상·원격 입력 동작과 분리했습니다. 첫 통합 시험에서 Pion이
    `StreamInfo.ID`에 화면의 고정 이름 대신 임의 SDP 트랙 ID를 전달해 상관이 실패했습니다.
    코덱 필터로 수정한 뒤 Go race 전체, `go vet`, 브라우저 단위 11/11, 합성 H.264 직접
    경로 59프레임과 강제 로컬 TURN 59프레임 E2E에서 host frame ID 매핑이 통과했습니다.
    `./scripts/build-macos.sh` 및 `codesign --verify --deep --strict dist/AeroDesk.app`도
    통과했습니다. 호스트 로그의 `displayAckRoundTripNs`는 RTP writer 호출→브라우저 표시
    콜백→응답 telemetry까지의 왕복값으로만 기록하며 물리 화면 지연이 아닙니다.
    2026-12-07 M2 MacBook Air에서 최신 `AeroDesk.app`과 로컬 Chrome viewer를 연결해
    실제 1470×956 화면을 6초간 수신했습니다(326 decoded frames, 1,099 RTP packets,
    0 packet loss; 309개의 `requestVideoFrameCallback` 표본에 host frame ID 상관 확인).
    unified log에서 1초 간격 요약 7개를 확인했고 각각 256개 표본을 포함했습니다.
    이 구간의 캡처→인코더 출력 p50은 6.75–7.20 ms, p95는 10.43–10.71 ms,
    encoder queue wait p50은 25.58–26.67 µs, p95는 80.9–175.3 µs,
    `WriteSample` 호출 p50은 0.261–0.283 ms, p95는 0.608–1.041 ms였습니다.
    `viewer_display_ack_rtt` p50은 27.36–28.98 ms, p95는 37.6–45.8 ms였습니다.
    이는 RTP writer→브라우저 표시 callback→응답 telemetry의 왕복이며 물리적 화면 지연은
    아닙니다. 같은 Mac의 loopback 시험이며 외부 네트워크·입력→표시 지연 또는 RDP 비교가
    아닙니다. 실제 촬영 대조, 원격 Mac 화면에서의 연결, RDP 실측은 미완료입니다.
    2026-12-07 Cloud Linux Docker 검증에서는 Go race 테스트·vet·실행 파일 빌드와
    합성 H.264 직접 연결 및 강제 로컬 TURN E2E가 모두 통과했습니다. 각 경로에서
    640×360 영상 60프레임을 디코딩했고 ICE 후보는 각각 `host/host`, `relay/relay`였습니다.
    이는 Go 엔진·릴레이·브라우저의 영상·입력 전달과 수동 재접속을 포함한 가상 소프트웨어
    경로이며 네트워크 장애 자동 복구는 확인하지 않았습니다. ScreenCaptureKit, TCC,
    하드웨어 VideoToolbox, CGEvent 및 물리 디스플레이 동작을 검증하지 않습니다.
    Cloud Linux 추가 단위 검증에서는 telemetry 이벤트 10,020개를 기록해 10,000개 상한,
    보존 구간의 순번·시간, p50/p95 요약값을 확인했습니다. 이는 bounded in-memory telemetry
    계산 검증이며 12시간 실제 세션이나 물리적 입력→표시 지연을 검증하지 않습니다.
    추가 코드 점검에서 표본 2개의 p95가 최댓값보다 낮게 계산되는 문제와 입력 ack가 누락될 때
    상관 대기 Map이 무한히 커질 수 있는 경로를 확인했습니다. 브라우저 p50/p95를 호스트 요약과
    같은 nearest-rank 방식으로 계산하고 입력 ack 대기 상관을 4,096개로 제한했으며, 프레임 표시 상관도
    같은 FIFO 상한 도우미를 사용하도록 통일했습니다. 단위 테스트 14/14, Go race/vet와 임베디드
    바이너리 빌드, 직접 E2E(640×360 69프레임), 강제 로컬 TURN E2E(71프레임)가 통과했습니다.
    이는 계측 요약과 가상 소프트웨어 경로의 검증이며 실제 입력→표시나 RDP 성능 판정은 아닙니다.
    자세한 환경과 경계는 [Cloud Docker 가상 기기 경로](docs/validation.md#cloud-docker-가상-기기-경로-2026-12-07)에
    기록했습니다. 따라서 AD-013 성능 비교와 AD-001 Mac 실기기 기준은 계속 미완료입니다.
  - 병합 근거: PR [#38](https://github.com/zxcv859500/Aerodesk/pull/38)의 최신 head
    `03e64b4891c899ac76eeadab94a8a8b7ee155625`를 독립 리뷰하고, GitHub Actions run
    [47797669975](https://github.com/zxcv859500/Aerodesk/actions/runs/47797669975)의
    Linux·macOS·Windows job 성공을 확인했습니다. PR은 squash merge commit
    `e093a1377abae226f94dd29f883d684b852455cd`로 병합됐고 같은 SHA가 `origin/main`에
    반영된 것을 확인했습니다.

  - PR #70 merge 기록: 최종 head `72cb93912aac4e3c8e4d02888b0bbc05e0f9c3af`의 [독립 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/70#issuecomment-7493600958)는 첫 P2 지적이 수정됐고 남은 실행 가능한 발견 사항이 없다고 확인했습니다. `npm --prefix web test` 12/12가 통과했습니다. 이 head에는 GitHub Actions run/status가 생성되지 않았고 branch에 필수 체크도 설정되지 않아, 로컬 결과만 검증으로 기록합니다. PR #70은 squash merge commit `e184740d302943dfec836cf6781c820e92f06040`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다. AD-013의 실제 12시간 세션, 입력→표시 지연과 RDP 비교는 계속 미완료입니다.
  - PR #78 병합 근거 (2026-12-07): 최종 head `71f61193b0a8ccf5beaf03278d1d28ebf6fc700c`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/78#issuecomment-7499624329)는 p50/p95 nearest-rank 일치, 상관 Map 상한 및 문서 범위를 확인해 실행 가능한 발견 사항이 없다고 기록했습니다. GitHub Actions PR run [47945497921](https://github.com/zxcv859500/Aerodesk/actions/runs/47945497921)의 Linux·macOS·Windows job이 모두 성공했습니다. 동일 head의 중복 push run `47945486437`은 quota 절약을 위해 취소했고 검증으로 사용하지 않았습니다. PR #78은 squash merge commit `20d347162537d33b33ff91dee98a4a137f57c365`로 병합됐고 GitHub의 Merged 상태 및 `origin/main`에서 확인했습니다. 물리 입력→표시 측정, 외부망과 RDP 성능 비교는 계속 미완료입니다.
- [ ] **AD-001 · Mac 실기기 화면 캡처 — 외부 환경 필요**
  - 필요한 환경: M2 이상·macOS 14 이상 Mac, 화면 기록 권한, 내장/외장 디스플레이 및
    디스플레이를 연결하지 않은 MacBook 검증 환경.
  - 완료 기준: 권한 거부/허용/재실행, 실제 하드웨어 H.264 인코더 사용,
    정지 화면의 첫 프레임·재연결, 내장/외장 화면 및 Retina 배율을 확인합니다.
    추가 필수 기준: 외장 모니터와 켜진 내장 패널 없이 전원만 켜진 MacBook에서
    AeroDesk가 캡처 가능한 화면을 제공하고, 원격 접속 중 Mac이 잠자기 상태로
    들어가지 않는지 확인합니다. HDMI 더미 플러그는 요구사항을 충족하지 않습니다.
  - 임시 방침 (2026-12-07): 현재 개발 회귀에는 AD-026 Cloud 가상 게이트를 사용합니다.
    ScreenCaptureKit/TCC, 실제 하드웨어 인코더, 무디스플레이·덮개·잠자기 동작은 가상 게이트로
    검증할 수 없으므로 이 항목은 완료하지 않으며 M2 이상 Mac 환경을 사용할 수 있을 때 재개합니다.
  - Mac 결과 (2026-12-04): M2 Mac14,2·macOS 27.2.1에서 수정 전 앱을 실행해
    ScreenCaptureKit의 화면 1 열거(1470 × 956)까지 확인했으나, H.264 하드웨어
    속성 조회가 `-12900`으로 실패했습니다. 앱과 같은 설정을 재현한 독립
    VideoToolbox probe에서 저지연 rate-control 옵션이 이 실패를 재현했고, 해당
    선택 옵션 제거 후 하드웨어 선택 속성 `true`를 확인했습니다. 이전 빌드의
    Screen Recording TCC 코드 요구사항이 새 빌드의 CDHash와 일치하지 않아 권한
    목록과 API 결과가 달랐습니다. 이전 권한 항목을 지우고 고정 경로 검증 앱을 다시
    등록한 뒤 화면 기록·손쉬운 사용 사전 확인이 모두 허용됐습니다. 수정본에서
    ScreenCaptureKit 캡처를 시작했고, 하드웨어 필수 H.264 인코더로 만든 화면 프레임을
    로컬 뷰어에 실제 표시했습니다. 첫 로컬 뷰어 연결도 성공했습니다.
  - 추가 구현 (2026-12-04): 공유 시작 시 IOKit `PreventUserIdleSystemSleep` assertion을
    만들고, 정상 중지·앱 종료 때 해제하도록 했습니다. 디스플레이가 잠드는 것을 막지는
    않습니다. CLT의 `MacOSX26.5.sdk`를 사용하는 `./scripts/build-macos.sh`는 통과했고,
    독립 IOKit probe에서 assertion 생성·해제를 확인했습니다.
  - 실앱 assertion 검증 (2026-12-04): 화면 기록이 허용된 검증 앱에서 로컬 릴레이
    `127.0.0.1:3001`로 공유를 시작했습니다. 공유 중 `pmset -g assertions`에 AeroDesk PID의
    `PreventUserIdleSystemSleep` / `AeroDesk active remote session` 항목이 나타났고,
    앱에서 공유 중지 후 같은 검색 결과가 사라졌습니다. 원격 뷰어 연결이나 입력은 보내지
    않았습니다. 이는 assertion 수명주기 확인이며, Mac이 실제 장시간 동안 잠들지 않는지,
    덮개 닫기 동작까지 확인한 결과는 아닙니다.
  - 디스플레이 절전 재현·복구 (2026-12-04): 첫 `pmset displaysleepnow` 시험에서
    ScreenCaptureKit이 `캡처할 디스플레이 또는 윈도우를 찾는 데 실패함`으로 중단되고
    공유가 종료되며 잠자기 assertion도 해제됐습니다. 복구 처리를 추가한 뒤 같은 시험을
    반복했을 때 패널이 꺼진 동안 공유 프로세스와 assertion이 유지됐고, 패널을 다시 깨운 뒤
    UI가 `접속 대기 중`으로 돌아왔습니다. 뷰어를 연결하지 않아 새 영상 프레임 수신은 확인하지
    않았습니다. 재시작 중 원격 입력은 차단하고 눌린 입력을 해제합니다.
    재시도는 기존 캡처 객체를 HostModel에서 분리한 후 비동기 중지를 기다려 늦게 온 종료 콜백이
    복구 세션을 종료하지 않게 하며, 대체 화면을 선택하면 화면 ID와 입력 경계도 함께 갱신합니다.
  - 최종 수정본 재시험 (2026-12-04): 수정본을 고정 경로 검증 앱에 설치하고 Screen Recording
    항목을 새 CDHash로 재등록했습니다. M2 MacBook Air·macOS 27.2.1에서 로컬 릴레이 공유 중
    `pmset displaysleepnow` 뒤 프로세스와 assertion이 유지됐고, `caffeinate -u -t 1`로 화면을
    깨우자 UI가 `접속 대기 중`으로 복귀했습니다. 공유를 중지한 뒤 assertion도 사라졌습니다.
    로컬 뷰어를 연결하거나 실제 원격 입력을 보내지는 않았습니다.
  - 새 빌드 실앱 전달 (2026-12-04): `./scripts/build-macos.sh`로 만든 앱이 화면 기록·손쉬운 사용
    권한을 모두 허용으로 인식했습니다. M2 Mac14,2·macOS 27.2.1에서 로컬 relay와 Chrome
    뷰어를 연결해 화면 1 (1470×956)의 실제 프레임 표시를 확인한 뒤 공유를 중지했습니다.
    같은 Mac 루프백 시험이며 외부망·외부 클라이언트 시험은 아닙니다. 원격 입력은 보내지
    않았습니다.
  - 새 빌드 권한 재검증 (2026-12-07): `dist/AeroDesk.app` (bundle ID
    `io.aerodesk.host`, ad-hoc CDHash `fa87c37053912cbf898c15a1ab0eae91f80c2939`)을
    화면 기록 목록에서 켜도 `CGPreflightScreenCaptureAccess()`가 거부를 반환했습니다.
    해당 앱의 ScreenCapture 권한 기록만 초기화하고 같은 빌드를 다시 등록한 뒤 종료·재실행하자
    앱이 권한을 허용으로 인식했습니다. ScreenCaptureKit이 내장 화면 1 (1470×956)을
    열거했고, 하드웨어 H.264 필수 인코더를 사용하는 공유 시작과 로컬 릴레이 연결을 확인했습니다.
    `pmset -g assertions`에는 앱 PID의 `PreventUserIdleSystemSleep` assertion이 나타났습니다.
    같은 빌드의 일회용 링크를 같은 Mac의 Chrome에서 열어 보기 전용 연결을 완료했습니다.
    화면 1의 프레임 수신
    통계는 58 fps, 손실 0%, 왕복 1 ms, 대역폭 0.70–1.48 Mbps였고, 같은 링크로 한 차례
    재연결한 뒤에도 58 fps·손실 0%를 확인했습니다. Chrome의 제어 모드는 보기 전용이었고
    실제 마우스·키 입력은 보내지 않았습니다. 화면이 온라인인 이 Mac의 로컬 루프백 검증입니다.
    시험 후 Chrome 탭을 닫고 호스트 공유를 중지했으며, 잠자기 assertion과 로컬 릴레이를
    종료했습니다.
  - 상태 표시 관찰 (2026-12-07): 뷰어가 연결되기 전 상단 상태는 `중계 서버 연결 중`에
    남았지만, 뷰어 연결 후 `원격 사용자 연결됨`으로 바뀌었습니다. 별도 로컬 Go 호스트 클라이언트는
    같은 릴레이에서 `ready` 이벤트를 받았습니다. 대기 상태 표시가 지연되는 원인은 아직 확정하지
    않았습니다.
  - 패널 끄기 중 영상 검증 (2026-12-07): M2 MacBook Air에서 일반 Chrome 뷰어는 macOS
    Video Wake Lock을 요청해 패널을 바로 다시 켰으므로 그 시도는 유효한 절전 시험으로 보지
    않았습니다. 이후 headless 로컬 뷰어로 다시 연결하고 `pmset displaysleepnow`를 실행해
    내장 패널이 꺼진 상태를 약 63초 유지했습니다. 패널이 꺼진 동안 AeroDesk 공유 프로세스와
    `PreventUserIdleSystemSleep` assertion, viewer 연결 상태는 유지됐지만 호스트 캡처 로그와
    실제 viewer 프레임 수신은 멈췄습니다. 화면을 깨우자 연결을 새로 맺지 않고 캡처 로그와 프레임
    수신이 재개됐습니다. 패널이 물리적으로 연결된 채 꺼진 시험이므로 분리·미연결 디스플레이,
    덮개 닫기 또는 전원만 켜진 무디스플레이 요구사항을 충족하지 않습니다.
  - 로컬 회귀: `./scripts/build-macos.sh`, `codesign --verify --deep --strict
    dist/AeroDesk.app`, `go test -race ./...`, `go vet ./...`, `npm --prefix web test`
    (11/11), 직접 `npm run test:e2e`, 강제 로컬 TURN `E2E_TURN=1 npm run test:e2e`,
    `git diff --check`가 통과했습니다. E2E 영상은 합성 영상입니다.
  - 헤드리스 경로 조사: 호스트 Mac용 `CGVirtualDisplay` 생성 선언은 설치된 SDK의
    CoreGraphics 헤더에서 찾지 못했습니다. IOKit `IOHIDLib.h`에는 가상 디스플레이 등록·해제·영역
    변경 함수가 선언되어 있지만 `Used by Window Server only` 주석과 macOS 11부터의 폐기 표시가
    있어 제3자 AeroDesk 앱의 지원 경로로 간주하지 않았습니다. 일반 앱에서의 런타임 동작은
    검증하지 않았습니다. `PGDisplay`는 가상 머신 게스트 화면용이고 Apple Screen Sharing의
    가상 화면은 별도 High Performance 세션 기능입니다. 2026-12-06 Apple 가이드를 재확인한 결과,
    Apple silicon·macOS Sonoma 14 이상에서 Mac-to-Mac High Performance 화면 공유 세션에
    가상 디스플레이 1개 또는 2개를 선택할 수 있습니다. 이는 AeroDesk의 현재 ScreenCaptureKit
    경로에서 호출할 수 있는 공개 생성 API가 아니며 Windows AeroDesk viewer가 해당 세션을
    요청하지도 않습니다. [Apple 화면 공유 가이드](https://support.apple.com/en-az/guide/mac-help/mchl1883115d/27/mac/27).
    같은 날 CoreGraphics runtime에서 `CGVirtualDisplayDescriptor`, `CGVirtualDisplay`,
    `CGVirtualDisplayMode` 클래스 및 생성/설정 선택자의 존재만 조회했습니다. 공개 SDK 선언이나
    실행 검증은 없고 실제 디스플레이는 만들지 않았습니다. 이 비공개 경로를 실험할지 요구사항을
    조정할지 결정되기 전까지 단독 AeroDesk 가상 화면 경로는 미확정입니다.
  - 미완료: 정지 화면의 첫 프레임·뷰어 재연결, 외장 화면·Retina 배율, 화면이 연결되지 않은
    MacBook의 가상 화면, 실제 시스템 잠자기 및 덮개를 닫았을 때의 동작은 확인하지 않았습니다.
    현재 코드는 시작할 때 `SCShareableContent`의 디스플레이가 비어 있으면 중단하며 가상
    디스플레이를 만들지 않습니다. 2026-12-07 패널 끄기 시험에서 실제 영상 전송은 패널이 꺼진
    동안 멈췄다가 화면을 깨우면 재개됐습니다. 패널이 물리적으로 연결된 상태의 결과이므로
    디스플레이 없는 MacBook은 아직 지원되지 않습니다. CI 빌드는 이 실기기 검증을 대체하지 않습니다.
  - 실행 환경 및 산출물 정리 (2026-12-07): 현재 Cloud 환경에는 Linux 기본 executor만
    연결되어 있고 인계된 Mac worktree 경로는 이 작업공간에 마운트되어 있지 않습니다.
    현재 `/workspace/Aerodesk`에는 확인된 `dist` 또는 `macos/.build` 디렉터리가 없으며,
    다른 사용자 경로를 추측하거나 삭제하는 명령은 실행하지 않았습니다. 따라서 이 기록은
    인계된 Mac worktree의 산출물 정리를 완료했다는 뜻이 아니며, Mac 환경이 연결될 때
    정확한 경로를 먼저 확인한 뒤 안전하게 정리해야 합니다.
  - 병합 근거: PR [#36](https://github.com/zxcv859500/Aerodesk/pull/36)의 head
    `dd6c524b8c5772f0a787a05fb1a89cdc48c811f4`에서 독립 리뷰 결과 발견 사항 없음을
    확인했고, GitHub Actions run
    [47780506222](https://github.com/zxcv859500/Aerodesk/actions/runs/47780506222)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR은
    `2978cae52e3c037e2511cf93bac5a28cb55665a1`로 병합되었고 `origin/main`에서
    같은 merge commit을 확인했습니다.
  - 상세 결과: [Mac 실기 캡처·인코더 검증](docs/validation.md).

- [ ] **AD-002 · 원격 입력과 제어 해제 — 외부 환경 필요**
  - 선행: AD-001. 필요한 환경: Windows/macOS 클라이언트와 Mac 손쉬운 사용 권한.
  - 완료 기준: 실제 클릭 좌표, 드래그·스크롤, 한글/영문 입력, 키보드 배열,
    Command/Control 조합을 확인합니다. 양쪽 제어 허용, 포커스 이탈·연결 종료 때
    눌린 키/버튼 해제도 확인하고 전달되지 않는 예약 단축키를 기록합니다.
  - Mac 권한 재검증 (2026-12-04): 고정 경로 검증 앱의 Accessibility TCC 항목을
    초기화하고 설정에서 다시 등록한 뒤 앱을 재실행했습니다. 새 프로세스에서
    손쉬운 사용 권한이 허용으로 인식되고, 공유 중 호스트의 키보드·마우스 제어
    스위치가 활성화되는 것을 확인했습니다.
  - 최신 빌드 권한 상태 (2026-12-04): 개인정보 보호 및 보안에서 새 `AeroDesk.app`의
    손쉬운 사용 권한을 켜고 앱을 재실행했습니다. 앱 설정은 화면 기록·손쉬운 사용 모두
    허용으로 표시했고, 공유 중 호스트 제어 스위치가 활성화됐습니다. 로컬 뷰어는 연결했지만
    실제 클릭·키 입력은 보내지 않았습니다.
  - Mac 로컬 입력 (2026-12-07): M2 MacBook Air의 로컬 viewer에서 시험 전용 빈 TextEdit
    문서를 대상으로 정규화 좌표 클릭과 ASCII 키 입력을 확인했습니다. 원격 클릭으로
    볼드체 도구를 켰다가 원상 복구했고, `KeyA`는 문서에 `a`를 입력했습니다. Shift를 누른 채
    `KeyA`를 보내고 호스트가 연결을 종료한 뒤 재연결해 `KeyA`를 보냈을 때 소문자 `a`가
    입력되어 연결 종료 시 Shift 상태 해제를 확인했습니다. 시험 문서는 비운 뒤 휴지통으로
    옮겼고, viewer 연결·호스트 공유를 종료했습니다.
  - 후속 자동화 시도 (2026-12-07): 같은 Mac의 Chrome viewer에서 빈 TextEdit으로 짧은 원격
    문자를 보내려 했으나 문서 변경을 확인하지 못했습니다. 호스트는 `Invalid or excessive
    control messages`를 표시하며 제어 스위치를 껐습니다. 코드상 문자열이 아닌 메시지 또는
    초당 240개·burst 480개 제한 초과에 해당하지만 실제 형식/속도는 수집하지 못했습니다.
    자동화 폭주와 정상 사용자 입력 회귀를 구분할 수 없어 미확정이며, 별도 클라이언트의
    저속 단일 입력으로 재현해야 합니다.
  - 호스트 제어 상태 진단 (2026-12-07): 새 headless viewer 연결 뒤 호스트의
    “키보드 및 마우스 제어 허용” 스위치가 off인 것을 확인했습니다. 연결 전에 켜 둔 설정은
    HostModel의 새 viewer `ready` 처리에서 off로 초기화됩니다. 스위치를 켜기 전 실행한
    자동화의 59 `input-sent` / 59 `input-ack` 표본은 Go data channel 수신만 확인하며
    `InputController`의 CGEvent 전달이나 대상 앱 반영을 증명하지 않습니다. 시험 문서는
    그대로 비어 있었습니다. 이 전경 앱 미확인 시도는 대상 앱 전달 성공으로 계산하지 않습니다.
  - 전경 앱 확인 후 입력 (2026-12-07): 같은 Mac의 loopback relay와 headless Chrome viewer를
    사용했습니다. 새 viewer 연결에서 호스트 제어 스위치가 off로 초기화되어 연결 뒤 켰고,
    `System Events`에서 실제 앞쪽 앱이 TextEdit인 것을 확인한 다음 시험 전용 빈 문서에
    키 입력을 보냈습니다. 59개 `input-sent` 모두 `input-ack`를 받았고, `aerodesk input probe 2026`에
    해당하는 키가 현재 한글 입력 소스에서 한글 자모로 문서에 나타났습니다. 문서는 다시 빈 상태로
    복원했습니다. 따라서 이 표본은 Mac 로컬 실제 앱 입력을 증명하지만 영문 입력 소스 전환은 증명하지 않습니다.
  - 원격 포인터·스크롤 관찰 (2026-12-07): 같은 Mac의 headless Chrome viewer에서 TextEdit 시험 문서를
    대상으로 좌우 letterbox 여백을 보정한 정규화 좌표 이벤트 7개와 wheel 이벤트 1개를 보냈고,
    모두 `input-ack`를 받았습니다. TextEdit의 선택 상태와 스크롤바 값은 바뀌지 않았습니다.
    같은 문서에서 로컬 스크롤은 스크롤바를 움직였습니다. ACK만으로 운영체제 동작을 증명하지 않으며,
    원격 클릭·드래그·스크롤은 계속 미검증입니다.
  - 자동 종료 시 연결 표시 버그 (2026-12-07): headless viewer 프로세스가 종료된 뒤 120초가 지나도
    호스트 UI에 `원격 사용자 연결됨`과 제어 허용이 남아 있었습니다. 호스트에서 `접속 종료`를
    눌러 복구했습니다. 원인은 Go peer의 Pion `Disconnected` 처리에서 입력 release만 알리고
    연결 상태 이벤트를 보내지 않아 Swift `HostModel.isConnected`가 그대로 남는 경로였습니다.
    `disconnected` 상태와 release 이벤트를 모두 보내도록 수정했고,
    `TestDisconnectedPeerReportsStatusAndReleasesInput` 및 기존 WebRTC 통합 테스트가 통과했습니다.
    추가로 `go test -race ./...`, `go vet ./...`, 브라우저 단위 테스트 11/11,
    `./scripts/build-macos.sh`, `codesign --verify --deep --strict dist/AeroDesk.app`가
    통과했습니다. CLT 26.5 SDK 빌드에서 기존 Swift 포인터·linker 경고가 나왔지만 빌드와
    서명 검증은 성공했습니다. Go 수정 커밋 `ea04432`는 GitHub Actions run `47765375062`의
    `engine-and-viewer`, `macos-build`, `windows-and-viewer` 세 job도 통과했습니다.
    해당 호스티드 경로는 합성 입력·영상과 빌드를 확인하며, 실제 앱 UI의 갑작스러운 viewer
    종료나 물리 Mac 입력 효과를 대체하지 않습니다. 새 빌드에서 앱 UI 복귀를 재시험하지 않았습니다.
  - 정리 (2026-12-07): 호스트 공유와 loopback relay를 중지했고, 임시 TextEdit 문서를 비웠으며
    시험용 서버 주소를 설정에서 지웠습니다. 이전 Mac 로컬 시험에서 Shift 해제는 확인했으나,
    이번 입력 시험은 연결 종료 중 마우스 버튼 해제를 검증하지 않습니다.
  - 미완료: 실제 클릭 좌표·드래그·스크롤, 영문 입력 소스 전환과 키보드 배열, Command/Control 조합,
    포커스 이탈·자동 연결 종료 시 눌린 마우스 버튼 해제, 예약 단축키, 별도 Windows/macOS 클라이언트,
    외부 네트워크 검증은 수행하지 않았습니다. AD-002를 완료 처리하지 않습니다.

- [ ] **AD-003 · 인터넷 서버 배포 — 외부 환경 필요**
  - 필요한 환경: 사용할 Linux VPS, 공인 IPv4, 도메인/DNS 및 서버 접근 방법.
    Docker/Compose와 방화벽 설정 권한이 필요합니다.
  - 완료 기준: HTTPS/WSS 중개 서버와 coturn을 실제 서버에 배포하고 인증서,
    호스트 등록, TURN 자격 증명 발급을 확인합니다. 운영 주소와 재시작 절차를 기록합니다.
  - 결과: 배포 구성·컨테이너 시험 완료, 실제 서버 배포는 미실행.
  - Cloud 가상 전체 배포 smoke test 추가: `scripts/test-deployment-e2e.sh`가 임시 localhost/Caddy 내부 CA와
    loopback listener로 HTTPS/WSS, host 등록, TURN REST credential 검증 및 coturn allocation을 확인하고
    Linux CI에서 실행하도록 했습니다. Node/Bash/sh 구문 검사와 `npm --prefix web test` 26/26이 통과했습니다.
    로컬 Compose 실행은 Docker VFS의 Go builder 저장 공간 부족(`no space left on device`)으로 완료되지 않았습니다.
    첫 hosted run `48728960797`의 443 권한 preflight, `48730182718`의 TURN URL 개수 가정, `48730722108`의
    HMAC 입력 계산 오류를 차례로 수정했습니다.
  - PR [#104](https://github.com/zxcv859500/Aerodesk/pull/104) 병합 기록 (2026-12-11): 최종 head
    `b635b86c36e5afb15691c905c50fdb365f03aac0`의 Actions run
    [`48732443357`](https://github.com/zxcv859500/Aerodesk/actions/runs/48732443357)에서 Linux·macOS·Windows
    job이 모두 성공했습니다. 전체 Compose smoke에서 HTTPS/WSS, host/viewer 등록, 양 TURN URL과 HMAC,
    coturn allocation을 확인했습니다. 1차 독립 리뷰는 상속 `AERODESK_*` 설정으로 loopback 격리가 우회될 수 있는 점과
    HMAC 값이 실패 로그에 노출되는 점을 지적해 수정했고, 같은 리뷰어의 2차 검토는 추가 발견 사항 없음을 확인했습니다
    ([1차](https://github.com/zxcv859500/Aerodesk/pull/104#issuecomment-7612697359),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/104#issuecomment-7612809632)). PR은 squash merge commit
    `bc7d45b49c743376c5e30983c34571242343ab2e`로 병합됐고 같은 SHA를 `origin/main`에서 확인했습니다.
    이 가상 검증은 공인 VPS, DNS·공개 인증서, 외부 도달성, 운영 방화벽과 재시작을 확인하지 않았으므로 AD-003은 미완료입니다.
  - 절차: [인터넷 배포 안내](docs/deployment.md).

- [ ] **AD-004 · 서로 다른 네트워크에서 연결 — 가상 경로 추가, 실제 네트워크 미검증**
  - 실제 완료 선행: AD-001, AD-002, AD-003. 실제 기기·서로 다른 네트워크가 필요합니다.
  - 완료 기준: 직접 연결, 실제 coturn을 통한 TURN/UDP, UDP 차단 시 TURN/TCP에서
    실제 Mac 영상·입력·재접속을 확인합니다. 선택된 ICE 경로와 시험 조건을 기록합니다.
  - 가상 검증 가능 범위: 합성 미디어로 직접 경로와 coturn TURN/UDP, UDP client ingress를 끈
    TURN/TCP 경로를 확인합니다. forced relay 선택, video/input, signaling 복구와 credential 갱신을 검사합니다.
  - 가상 검증 (2026-12-11): `npm run test:e2e:coturn`에서 Docker coturn 4.19.2를 loopback에만
    바인딩해 TURN/UDP와 UDP listener를 끈 TURN/TCP를 각각 실행했습니다. UDP는 relay-only ICE로, TCP는
    Chromium direct UDP 차단 정책과 relay-only ICE로 검증했습니다. ICE stats의 `relay/relay`, 요청 transport와 일치하는 `relayProtocol`, TURN URL을
    확인했습니다. 두 경로에서 합성 1280×720 영상 158–160프레임, audio, keyboard/pointer/wheel/clipboard,
    signaling 재접속 및 relay 재시작 후 영상 복구, TURN credential 재발급·refresh 회귀가 통과했습니다.
    상세 범위는 [AD-004 coturn TURN/UDP·TURN/TCP 가상 미디어 경로](docs/validation.md#ad-004-coturn-turnudpturntcp-가상-미디어-경로-2026-12-11)에
    있습니다.
  - 미검증: 실제 host/client Mac, 외부 네트워크·NAT·firewall 통과, 공인 coturn의 TURN/UDP·TURN/TCP와
    Mac 화면 캡처·OS 입력은 확인하지 않았습니다. AD-004 전체는 완료 처리하지 않습니다.
  - PR [#102](https://github.com/zxcv859500/Aerodesk/pull/102) 병합 기록 (2026-12-11): 최종 head
    `d7e96b3bc2c9009d85791a0e08c21af42e362049`의 독립 리뷰는 실행 가능한 발견 사항이 없다고 확인했습니다
    ([리뷰 로그](https://github.com/zxcv859500/Aerodesk/pull/102#issuecomment-7610949048)). GitHub Actions
    [run 48720168649](https://github.com/zxcv859500/Aerodesk/actions/runs/48720168649)의 Linux·Windows·macOS
    job이 모두 성공했습니다. PR은 squash merge commit
    `fcbe10a4b836f17064e5a27c37bb48e5a05ad7a7`로 병합됐고 같은 SHA를 `origin/main`에서 확인했습니다.
    이 병합은 가상 검증 범위만 반영하므로 AD-004는 계속 미완료입니다.

- [ ] **AD-005 · Windows RDP 기준 성능 측정 — 대기**
  - 선행: AD-013, AD-004. 같은 클라이언트·해상도·유사 화질·네트워크 조건으로
    RDP와 비교하고 Windows/Mac 호스트의 하드웨어·OS 차이를 기록합니다.
    같은 Mac의 VNC/화면 공유 비교는 보조 기준으로 사용합니다.
  - 완료 기준: 정지 문서·스크롤/창 이동·동영상에서 입력→표시 지연, 대역폭,
    프레임률, CPU/GPU 사용량과 글자 가독성을 기록합니다. 중앙값/p95와 재현 절차를
    남기고 AD-013의 기준별 통과/실패를 판정합니다. RTT를 입력→표시 지연으로 대체하지 않습니다.
  - 결과: 미측정. RDP와 동등하거나 VNC보다 빠르다는 결론은 아직 내리지 않습니다.
  - 방법: [성능 비교 계획](docs/validation.md#성능-비교).

- [ ] **AD-007 · RDP 목표 달성을 위한 지연·대역폭 개선 — 대기**
  - 선행: AD-005의 측정 결과. 장시간 사용 문제는 AD-006 결과도 반영합니다.
  - 검토 후보: 커서 분리, 변경 영역·콘텐츠별 전송, 텍스트 품질, 혼잡 제어와
    패킷 전송 속도 조절, 프레임 큐, 인코딩/키프레임 정책. 브라우저 지연이
    병목이면 네이티브 클라이언트도 비교합니다. 모두 구현이 확정된 기능은 아닙니다.
  - 완료 기준: 확인된 병목을 개선하고 같은 조건의 전후 결과를 남깁니다.
    AD-013의 성능 기준과 화질·입력·재접속 회귀를 확인합니다. 기준 미달이면 미완료로 유지합니다.
  - 커널 드라이버 판단: 사용자 공간 최적화 후에도 캡처/OS 경로가 주요 병목이고,
    드라이버가 이를 줄일 수 있다는 API·시제품 근거가 있을 때 도입 여부를 결정합니다.
    현재 필요성은 입증되지 않았으며 영구 제외하거나 성능 해결책으로 확정하지 않습니다.

## P1 — 안정화와 배포 준비

- [x] **AD-040 · 저장소 비밀정보·공급망 보안 점검 — 완료 (PR #111 병합)**
  - 범위: 추적 파일과 Git 이력의 credential·개인정보 후보, Go/npm/Swift/NuGet 의존성,
    GitHub Actions와 컨테이너 이미지 참조, 배포 권한 경계를 점검합니다.
  - 완료 기준: 현재 트리에서 실제 credential이 없음을 확인하고, 검증된 취약 의존성을 갱신하며,
    외부 실행 참조를 immutable SHA/digest로 고정합니다. 정적 분석과 기존 quota-free 회귀 검증이
    통과해야 합니다. 실제 서비스 자격 증명 회전·외부 서버·macOS/Windows OS 동작은 범위에 포함하지 않습니다.
  - 2026-12-17 점검: Gitleaks 8.30.1 현재 트리 검사에서 누출 없음. Go OSV 28개 모듈 검사와
    govulncheck에서 취약점 0건, `npm audit`에서 취약점 0건을 확인했습니다. Go 모듈 세 개를
    보안 수정 버전으로 갱신하고 GitHub Actions·Docker image·Windows installer build tool을
    immutable SHA/digest로 고정했으며, CI E2E에서 동적으로 받던 FFmpeg 의존성은 추적하는 H.264 fixture로
    대체했습니다.
    `npm run test:e2e`와 `E2E_TURN=1 npm run test:e2e`가 로컬 Linux에서 모두 통과해 fixture 기반 direct 및
    forced-TURN 영상·복구 경로를 확인했습니다.
    Dependabot에 Swift·NuGet 생태계도 추가했습니다. 전체 Git 이력 검사에서 잡힌 네 항목은
    과거 로컬 테스트 fixture와 키 타입 식별자 오탐이었습니다. 현재 테스트 secret은
    실행마다 임의 생성하고 타입 식별자를 바꿨습니다. 현재 디렉터리 검사에서는 발견되지 않습니다.
  - 공개 Git commit metadata에 개인 이메일 주소가 포함된 이력이 확인되어 AD-041로 분리했습니다.
    해당 항목은 소스 credential이 아니며 공개 이력 재작성/강제 푸시 없이 제거할 수 없습니다.
  - 상세 명령, 결과, 보안 경계와 미검증 범위는 [저장소 보안 점검](docs/validation.md#ad-040-저장소-비밀정보-및-공급망-보안-점검-2026-12-17)에 기록합니다.
  - 최종 head `a2263e572324ba4bd5ae65fe27b2462d2b297ab4`의 Actions run [49966033282](https://github.com/zxcv859500/Aerodesk/actions/runs/49966033282)에서 Linux·macOS·Windows 검사가 모두 통과했습니다. 독립 리뷰는 실행 가능한 발견 사항이 없음을 확인했고([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/111#issuecomment-7793809208)), 미해결 인라인 리뷰 스레드도 없었습니다. PR [#111](https://github.com/zxcv859500/Aerodesk/pull/111)은 squash merge commit `07afe24ebada6b92986a0e2e4c173702c2768fd8`로 병합됐고, GitHub와 `origin/main`에서 같은 SHA를 확인했습니다.

- [ ] **AD-041 · 공개 Git 이력의 개인 이메일 메타데이터 정리 — 저장소 소유자 결정 필요**
  - 공개 저장소의 기존 commit author metadata에 개인 이메일이 포함되어 있습니다. credential 노출은
    아니지만 공개 개인정보입니다.
  - 삭제하려면 기존 commit/tag 참조를 재작성하고 원격 브랜치에 강제 푸시해야 합니다. 기존 clone·fork·PR
    참조의 SHA도 바뀌거나 남을 수 있어 영향과 제거 범위를 먼저 정해야 합니다. 소유자 승인 전에는
    공유 이력을 덮어쓰지 않습니다.

## RDP 대비 격차 분석에서 추가된 작업

- [x] **AD-014 · Windows RDP 대비 기능 격차 분석 — 완료**
  - 근거: [RDP 격차 분석](docs/rdp-gap-analysis.md), 공식 Microsoft 자료 링크와
    현재 AeroDesk 구현을 영역별로 대조했습니다. 성능 동등성은 주장하지 않고
    AD-005·AD-013의 측정 대상으로 분리했습니다.
- [ ] **AD-015 · 세션 연속성·재연결·TURN 자격 증명 갱신 — 가상 갱신 구현, 외부 실측 미검증**
  - 구현: viewer 연결 끊김 뒤 최대 3회 제한 백오프로 signaling을 새로 인증하고 새 ICE/TURN
    설정으로 재협상합니다. TURN 자격 증명은 viewer 재접속 때 viewer와 host 양쪽에 다시 발급합니다.
  - Cloud 가상 회귀 (2026-12-07): E2E에서 연결된 viewer의 signaling WebSocket을 닫아
    브라우저 자동 복구, host의 기존 peer 해제, 새 signaling 인증·재협상을 확인했습니다. 직접
    연결과 강제 TURN 경유 모두 영상이 복구됐고, TURN 경로에서는 새 자격 증명의 SHA-256
    fingerprint가 이전 값과 달랐습니다. 이어 viewer를 대기시킨 채 로컬 relay 프로세스를
    종료·재기동해 host 자동 재등록을 확인했고, viewer 수동 재접속 후 직접/relay 영상이 복구됐습니다.
    초기 640×360 영상은 직접 경로 60프레임, TURN 경로 61프레임을 디코딩했고, 각 자동 복구와
    relay 재기동 뒤 새 peer에서 inbound RTP 영상 프레임 5개 이상이 디코딩되는 것도 확인했습니다.
    `web/input.test.js` 11/11,
    Docker Go race 전체와 vet도 통과했습니다.
  - Cloud TURN fixture 재기동 검증 (2026-12-07): `scripts/e2e.mjs`가 활성 forced-TURN 영상 연결 중
    Pion 로컬 TURN 프로세스를 종료하고 동일 IPv4 loopback UDP 포트에서 재기동했습니다. viewer가
    자동 recovery·새 signaling 인증·host 재협상을 마치고 새로운 TURN credential fingerprint,
    `relay/relay` 후보와 영상을 회복했으며 새 peer의 inbound RTP 프레임 5개를 확인했습니다.
    직접 E2E는 72프레임, 강제 TURN은 반복 실행에서 72·73프레임을 디코딩했습니다.
    `npm --prefix web test` 12/12, Docker `go test -race ./...`, `go vet ./...`, 두 실행 파일 빌드가
    통과했습니다. Cloud 컨테이너 빌드는 Git VCS metadata 오류 때문에 `-buildvcs=false`를 지정했습니다.
    이는 Pion 기반 loopback fixture 재기동이며 운영 coturn 장애, 실제 12시간 만료 또는 무중단 credential
    갱신을 검증하지 않습니다.
  - Cloud 만료 검증 (2026-12-07): `scripts/test-turn-tls.sh`에서 network-none coturn
    컨테이너에 유효 TURN REST 자격 증명으로 할당한 뒤, 만료 timestamp를 현재보다 한 시간
    이전으로 만든 자격 증명은 TLS 연결 후 coturn이 만료 오류를 기록하고 allocation을 거부하는
    것을 확인했습니다. 이는 만료 거부 경로의 가속 가상 시험이며 실제 12시간 경과, 브라우저의
    자동 갱신, 외부 relay 장애를 검증하지 않습니다.
  - 미완료: viewer의 WebSocket 종료와 relay 및 Pion TURN fixture 재기동은 로컬 fault injection입니다.
    실제 네트워크 전환, 운영 relay/coturn 장애·재시작, 12시간 자격 증명 만료 전후와 무중단 갱신은
    확인하지 않았습니다. 실기기·운영 relay·외부망에서만 확인할 조건은 미검증으로 유지하고,
    이 조건을 가상으로 구현·검증할 수 있는 후속 작업은 계속 진행합니다.
  - 병합 근거: PR [#42](https://github.com/zxcv859500/Aerodesk/pull/42)의 최종 head
    `35a705ad4a00235adbbacc0c6210dfc0350be94e`를 같은 독립 리뷰어가 재검토해 처음 발견한
    복구 영상 프레임 확인 문제의 해결과 남은 실행 가능 지적 없음을 확인했습니다. GitHub Actions
    run [47816603168](https://github.com/zxcv859500/Aerodesk/actions/runs/47816603168)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR은 squash merge commit
    `6d92fc3ad2a631181dc19ca650f96d3e88e9be1b`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다.
  - 후속 PR [#71](https://github.com/zxcv859500/Aerodesk/pull/71) merge 기록: head `4954e6d31a63cccf3b248b7eaff576552649652f`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/71#pullrequestreview-6228352456)는 두 변경 파일과 만료 거부 판정을 검토해 발견 사항 없음으로 기록했습니다. `bash -n scripts/test-turn-tls.sh`와 Docker coturn TLS/유효 할당/만료 거부/TEST-NET peer 시험이 로컬에서 통과했고, 같은 시험을 두 차례 실행했습니다. Actions run/status와 필수 체크는 보고되지 않았으며 로컬 결과만 사용했습니다. PR은 squash merge commit `501e679bf572d51f2480d5d95761cfde08e0d548`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다. 실제 12시간 만료, 브라우저 자동 갱신, 외부망과 실기기 검증은 계속 미완료입니다.
  - PR #75 병합 근거 (2026-12-07): 최신 head `891f74c143cde4ba3bb32c0f420335b2f648ac56`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/75#issuecomment-7497065074)는 loopback listener 경계, TURN 프로세스 재시작 후 새 peer·영상·credential fingerprint·`relay/relay` 확인과 문서의 미완료 범위를 검토해 실행 가능한 발견 사항 없음을 확인했습니다. PR Actions run [47925113950](https://github.com/zxcv859500/Aerodesk/actions/runs/47925113950)의 Linux `engine-and-viewer`, macOS `macos-build`, Windows `windows-and-viewer`가 모두 성공했고 직접·강제 TURN E2E를 포함합니다. 동일 head의 push run `47925069817`도 성공했으며 branch 필수 checks는 설정되지 않았습니다. 로컬 Docker Go race/vet/build, 브라우저 단위 12/12, direct 72프레임 및 forced-TURN 72·73프레임 재시작 복구 시험도 통과했습니다. PR #75는 squash merge commit `311ab94ac25dca309085e54dbe487038c9e691e8`로 병합됐고 GitHub Merged 상태와 `origin/main` ancestry에서 확인했습니다. 실제 12시간 만료, 운영 coturn·외부망 복구와 무중단 자격 증명 갱신은 미검증 상태로 남습니다.
  - 2026-12-10 가상 TURN 갱신 후속: 일반 browser room viewer가 TURN username의 만료 시각을 읽고,
    transport의 selectedCandidatePairId를 통해 실제 활성 ICE 후보 쌍이 relay일 때 만료 여유 5분
    (짧은 TTL은 10%)을 두고 bounded reconnect를 시작합니다. 기존 초당 stats 경로가 ICE route 변경을
    반영해 타이머를 갱신하며, 타이머 실행 직전에도 활성 후보를 재확인합니다. 새 signaling 등록에서
    viewer와 host의 TURN 자격 증명을 다시 발급하고 새 peer에서 영상을 복구합니다.
    direct ICE 및 STUN 전용 연결은 갱신 재접속을 예약하지 않습니다. `npm --prefix web test` 26/26,
    `go test -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' -buildvcs=false ./...`,
    `go vet -buildvcs=false ./...`, engine·TURN fixture 빌드, `node --check scripts/e2e.mjs`,
    `git diff --check`가 통과했습니다. 합성 H.264 direct E2E는 `host/host`에서 157프레임, forced local TURN
    E2E는 `relay/relay`에서 152프레임을 디코딩했습니다. 강제 TURN 시험은 stale relay pair와 선택된 host pair
    통계를 함께 주입해 재접속이 일어나지 않는 것을 확인한 뒤, 갱신을 실행해 새 username fingerprint와
    새 peer 영상 10프레임을 확인했습니다. 전체 명령·환경은 [가상 검증 기록](docs/validation.md#ad-015-가상-turn-자격-증명-갱신-2026-12-10)에 있습니다.
    실제 12시간 만료 전후·운영 coturn·외부망 복구·macOS capture와 장시간 동작은 확인하지 않았으므로
    AD-015는 미완료입니다. 이번 계획 재접속은 무중단 갱신이 아닙니다.
  - Cloud 가속 timer 회귀 (2026-12-11): forced local TURN 합성 영상 E2E에서 테스트용 장시간 갱신 timer를
    취소하고 production callback을 native browser timeout event loop에 10ms 뒤 예약했습니다. 콜백을 직접
    호출하지 않고 timeout event가 fired 상태를 남긴 뒤 signaling 재접속, 새 TURN username fingerprint,
    `relay/relay` 후보와 새 peer 영상 10프레임을 확인했습니다. 전체 시나리오에서 합성 영상 156프레임을
    디코딩했고 Linux suspend 복구 peer의 영상 14프레임과 AudioContext RMS `0.1268`도 확인했습니다.
    `npm --prefix web test` 26/26, engine·TURN fixture Go 1.27.4 build, `node --check scripts/e2e.mjs`가
    통과했습니다. 이는 브라우저 timer callback의 가속 시험이며 실제 TURN 12시간 만료 전후를 확인하지 않아
    AD-015는 미완료입니다. 근거: [가상 검증 기록](docs/validation.md#ad-015-가속-turn-갱신-timer-2026-12-11).
  - 2026-12-11 짧은 TTL 자동 갱신 후속: relay에 `AERODESK_TURN_CREDENTIAL_TTL`을 추가해 기본 12h,
    1m부터 최대 24h까지 자격 증명 만료를 설정할 수 있게 했습니다. browser E2E는 timing assertion과
    timeout 상한을 일치시키기 위해 `E2E_TURN_CREDENTIAL_TTL=1m`만 받으며, 2m 입력은 실행 전에 거부합니다.
    `E2E_TURN=1 E2E_TURN_CREDENTIAL_TTL=1m` 시험은 기다림을 압축하거나 callback을 직접 실행하지 않고
    browser timer의 자연 만료를 기다렸습니다. Pion loopback TURN 반복 시험에서 새 username fingerprint,
    갱신 후 영상 10프레임, `relay/relay` 후보와 전체 합성 영상 128프레임을 확인했습니다. Debian Coturn 4.6.1을
    임시 경로에 풀고 loopback-only UDP 서버로 별도 실행한 시험도 통과했습니다. 실제 TURN REST credential로
    `relay/relay`, `relayProtocol=udp`, credential 재발급과 갱신 후 영상 10프레임, 전체 합성 영상 127프레임을
    확인했습니다. 만료 시각이 1시간 지난 HMAC username을 Coturn이 거부해 client allocation이 실패한 것도
    확인했습니다. Linux suspend 복구 peer는 Pion 시험에서 영상 14프레임(AudioContext RMS `0.1677`), Coturn
    시험에서 10프레임(RMS `0.1195`)을 확인했습니다. Go 설정/race 테스트, `go vet`, engine·TURN fixture 빌드,
    Compose 설정 파싱, `node --check scripts/e2e.mjs`, 웹 단위 26/26이 통과했습니다. coturn Docker E2E는 VFS
    저장공간 부족으로 컨테이너 생성 전에 중단됐습니다. 따라서 고정 이미지 coturn 4.19.2 시험과 실제 12h
    만료·운영 외부망은 미검증이며 AD-015는 미완료입니다. 상세 결과와 제한은
    [짧은 TTL 검증 기록](docs/validation.md#ad-015-짧은-ttl-자동-갱신-2026-12-11)에 있습니다.
  - PR [#107](https://github.com/zxcv859500/Aerodesk/pull/107) 병합 기록 (2026-12-11): 최종 head
    `747ec80e8598498f1e0a9d4e8e1af9c1010f8e4c`에서 독립 리뷰가 E2E의 2m 입력과 60초 assertion 충돌을 찾아
    E2E TTL 입력을 1m로 제한했습니다. 같은 리뷰어의 재리뷰는 수정이 맞고 새 실행 가능 지적이 없다고
    확인했습니다 ([1차 기록](https://github.com/zxcv859500/Aerodesk/pull/107#issuecomment-7615451803),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/107#issuecomment-7615492135)). 수정 후 Pion 1m E2E,
    Debian Coturn 4.6.1 loopback UDP E2E와 만료 HMAC username 거부, Go race/vet/build, 웹 26/26,
    Compose 설정 파싱이 통과했습니다. `[skip ci]`로 Actions를 건너뛰었고 GitHub status는 없으며 로컬 결과를
    status check로 취급하지 않습니다. 미해결 review thread는 없었습니다. PR은 squash merge commit
    `288dfbe72169936a5711b6f1e95a73b798d5211b`로 병합됐고 GitHub의 Merged 상태 및 `origin/main` ancestry에서
    확인했습니다. Coturn 4.19.2 Docker harness, 실제 12h 만료, 운영 외부망과 native session은 미검증이라
    AD-015는 미완료입니다.
  - paired native authorization expiry 가상 회귀 (2026-12-11): directory API를 통해 host 승인과 audience별
    1시간 grant 발급을 만들고 가짜 시계로 만료를 검사합니다. 만료 시 grant·challenge·nonce 정리, relay gate 차단,
    status의 404 응답과 credential 비노출, 새 session challenge와 host가 받는 새 pending 요청을 확인합니다.
    요청은 자동 승인되지 않고 host 승인을 기다립니다. relay race 시험은 5초 만료의
    host/viewer WebSocket이 모두 닫히고 session room이 제거되는지 확인했으며 3회 반복 통과했습니다.
    Go 1.27.4 Linux runner에서 `go test -race -buildvcs=false -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./internal/directory ./internal/relay`가 통과했습니다.
    이어 두 패키지 `go vet`도 통과했습니다. 이는 기존 Docker runner의 로컬 결과이며 GitHub status check로 기록하지 않았습니다.
    실제 1시간 경과와 Windows/macOS native UI의 만료·재승인 흐름은 확인하지 않아 AD-015는 미완료입니다.
    상세 범위는 [paired native 만료 검증](docs/validation.md#ad-015-paired-native-session-authorization-만료-2026-12-11)에 있습니다.
  - PR [#109](https://github.com/zxcv859500/Aerodesk/pull/109) 병합 기록 (2026-12-11): 최종 리뷰 head
    `af690a8e680878630fc5dbceddc5bd80e6e0811f`에서 1차 P2 지적을 반영해 새 요청이 host pending 목록에
    나타나는 검증을 추가했습니다 ([1차 리뷰/수정 기록](https://github.com/zxcv859500/Aerodesk/pull/109#issuecomment-7619048865)).
    같은 독립 리뷰어의 2차 검토는 수정 해결과 추가 실행 가능 발견 사항 없음을 확인했습니다
    ([재리뷰](https://github.com/zxcv859500/Aerodesk/pull/109#issuecomment-7619049188)). Go race 테스트, relay 만료
    3회 반복, 두 패키지 `go vet`, `git diff --check`가 로컬 runner에서 통과했습니다. Actions run/status는 없고
    미해결 review thread도 없었습니다. PR은 squash merge commit
    `48736b4aba5a4a5b296430b7777117d456840589`로 병합됐으며 GitHub Merged 상태와 `origin/main` ancestry에서
    같은 SHA를 확인했습니다. 실제 1시간 경과와 native UI·외부망 검증은 남아 AD-015는 미완료입니다.
  - PR [#106](https://github.com/zxcv859500/Aerodesk/pull/106) 병합 기록 (2026-12-11): 최종 head
    `b2da1d72f3ec51be968fd897f21d4b01f9e67188`의 첫 독립 리뷰에서 영상 임계값 5/10 불일치를 찾아
    E2E에서 최소 10프레임을 강제하도록 수정했습니다. 같은 리뷰어의 재리뷰는 해결을 확인하고 추가
    실행 가능 지적 없음으로 결론 냈습니다 ([1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/106#issuecomment-7614482563),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/106#issuecomment-7614482933)). 수정 head에서
    Go 1.27.4 engine·TURN fixture build, `node --check scripts/e2e.mjs`, 웹 단위 26/26, forced local TURN E2E
    (156 합성 프레임, 갱신 영상 10프레임, suspend 복구 영상 14프레임·AudioContext RMS 0.1268),
    `git diff --check`가 통과했습니다. `[skip ci]`로 Actions를 실행하지 않았고 로컬 결과는 GitHub status가 아닙니다.
    미해결 review thread는 없었습니다. PR은 squash merge commit
    `ddba4e51fcbc3560b012ba44f9b5770aca0da050`으로 병합됐고 GitHub의 Merged 상태와 `origin/main`의
    HEAD 및 PR base의 ancestry에서 확인했습니다. 실제 12시간 credential expiry와 운영 coturn·외부망은 미검증입니다.
  - PR [#96](https://github.com/zxcv859500/Aerodesk/pull/96) 병합 근거 (2026-12-10): 최종 head
    `8dce726f11c934b57c8502adeb21373a12cf913e`에 대해 같은 독립 리뷰어가 두 번째 회차에서
    [실행 가능한 추가 지적 없음](https://github.com/zxcv859500/Aerodesk/pull/96#issuecomment-7596780197)을
    확인했습니다. [첫 리뷰와 수정·재검증 기록](https://github.com/zxcv859500/Aerodesk/pull/96#issuecomment-7596733131)은
    선택 후보 오판과 route 변경 추적 누락의 수정, 로컬 검증 결과를 기록합니다. 해당 head에 GitHub
    Actions run 및 combined status가 없었고 미해결 review thread도 없었습니다. PR은 squash merge commit
    `c122807705ee34f4a17c59db4ffcad1f2c698768`로 병합됐으며 GitHub의 Merged 상태와 `origin/main` ancestry에서
    확인했습니다. AD-015는 실제 12시간 만료·운영 coturn·외부망·실기기 동작이 미검증이므로 계속 미완료입니다.
- [x] **AD-016 · 동적 해상도·다중 디스플레이 범위 결정 — 완료 (설계 결정만)**
  - 코드 확인: 호스트는 공유 시작 전에 `SCDisplay` 하나를 선택하고, 캡처 시작 시
    원본 픽셀 크기를 최대 1920×1080으로 축소해 H.264 인코더와 ScreenCaptureKit 설정을
    고정합니다. 브라우저 창 크기 변경은 `object-fit: contain`으로 표시 크기만 바꾸며,
    포인터 매핑은 영상의 현재 intrinsic 크기를 사용합니다. 세션 중 해상도 협상이나
    복수 디스플레이 전송은 구현되어 있지 않습니다.
  - 결정: 동적 해상도 작업은 macOS 디스플레이 모드를 변경하지 않고, 뷰어 크기 변경에 맞춰
    캡처 출력과 H.264 프레임 크기만 세션 중 조정하는 범위로 정의합니다. 구현·합성 영상
    가상 검증은 AD-029로 분리합니다. ScreenCaptureKit·하드웨어 인코더·실제 화면 변경은
    AD-001의 Mac 검증을 통과하기 전까지 완료 처리하지 않습니다.
  - 결정: 동시에 여러 디스플레이를 보여주는 기능은 이 작업에 포함하지 않습니다. AD-012에서
    필요성과 우선순위를 먼저 정하고, 확정된 경우에만 별도 구현 작업을 추가합니다.
    현재 동작은 공유 시작 전에 고른 한 화면이며, 캡처 복구 시 대체 화면을 고르는 처리는
    동시 다중 화면 지원으로 간주하지 않습니다.
  - 근거: [RDP 기능 동등성 기준](docs/rdp-feature-parity.md),
    [RDP 격차 분석](docs/rdp-gap-analysis.md).
  - PR #80 병합 근거 (2026-12-08): 최종 head `7b62812e0f4306c6f9a25e5910c75e4a6a0f9465`의
    [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/80#issuecomment-7500781972)는
    코드 서술, AD-001/AD-012 의존성, 미완료 범위를 확인해 실행 가능한 발견 사항이 없다고
    기록했습니다. Actions PR run
    [47954113829](https://github.com/zxcv859500/Aerodesk/actions/runs/47954113829)의
    Linux·macOS·Windows job이 모두 성공했습니다. 중복 push run `47954089727`은 취소했고
    검증으로 사용하지 않았습니다. squash merge commit `496e65089e646c14688753024048184a254cd2b8`을
    GitHub의 Merged 상태와 `origin/main`에서 확인했습니다. 이 PR은 범위 결정만 완료했습니다.
    AD-029 구현과 AD-001 실기기 검증, AD-012 다중 디스플레이 우선순위 결정은 미완료입니다.
- [ ] **AD-029 · 뷰어 크기에 따른 세션 중 영상 해상도 조정 — 외부 환경 필요**
  - 범위: viewer의 유효 표시 크기 변경을 host에 전달하고, host가 macOS 디스플레이 모드는
    바꾸지 않은 채 캡처 출력 크기와 H.264 인코더 크기를 조정합니다. 오래되거나 잘못된
    요청의 제한, 빠른 크기 변경 합치기, 인코더 재생성 중 프레임·입력 처리, 새 SPS/PPS와
    키프레임을 포함한 복구 동작을 정합니다.
  - 가상 완료 기준: 합성 H.264 송신기가 세션 중 서로 다른 크기의 키프레임 스트림으로
    전환하는 직접·TURN E2E를 추가합니다. 브라우저 intrinsic 크기와 포인터 매핑이 새 크기에
    맞게 바뀌고, 전환 중 JS 오류·오래된 영상·입력 좌표 오류가 없음을 확인합니다.
  - 외부 완료 기준: AD-001 환경에서 실제 ScreenCaptureKit 캡처 크기 변경, 하드웨어 인코더
    재생성, Retina/외장 디스플레이 전환과 장시간 반복을 확인합니다. 가상 검증만으로 이
    외부 조건을 완료 처리하지 않습니다.
  - 구현: viewer의 ResizeObserver와 devicePixelRatio로 250ms 합성된 요청을 보내며,
    320×180~3840×2160 범위로 제한합니다. Go 제어 프로토콜이 크기를 검증하고, Mac host는
    원본 비율과 1920×1080 상한을 적용해 ScreenCaptureKit 출력과 H.264 인코더를 갱신합니다.
    재설정 중 프레임을 버리고 encoder 크기와 일치하지 않는 캡처 버퍼를 거르며, 인코더
    생성 실패 시 이전 크기 설정을 복구합니다. 이전 인코더에서 늦게 도착한 출력 콜백도
    capture queue에서 현재 인코더와 대조해 전환된 스트림에 섞이지 않도록 버립니다.
    마지막 완료 프레임은 IOSurface 기반 새 픽셀 버퍼로 변환해 새 인코더의 첫 IDR로
    넣으므로, 정지 화면에서도 해상도 전환 뒤 새 스트림을 시작할 수 있습니다. macOS
    디스플레이 모드는 변경하지 않습니다.
  - Cloud 가상 검증 (2026-12-08): `npm --prefix web test` 16/16, Docker `go test -race ./...`,
    `go vet ./...`, Go engine/turn-fixture 빌드가 통과했습니다. 빌드는 컨테이너에 Git VCS
    metadata가 없어 `-buildvcs=false`를 사용했습니다. 직접 WebRTC와 강제 TURN E2E에서
    뷰어 폭 변경을 Go host의 resize 이벤트로 전달하고, 시험 host가 합성 H.264 640×360과
    1280×720 스트림을 전환하는 것을 확인했습니다. 두 크기에서 브라우저 영상 디코딩과
    새 영상 intrinsic 크기 기준 포인터 좌표 전달이 통과했고, TURN 시험은 `relay/relay`
    후보 경로였습니다. 첫 E2E는 `resolution.js`의 embedded asset/HTTP allowlist 누락을
    찾아 수정한 뒤 직접·TURN 양쪽이 통과했습니다. 상세: [AD-029 가상 검증](docs/validation.md#ad-029-동적-해상도-가상-e2e-2026-12-08).
  - 미완료: 위 E2E는 합성 송신기가 새 해상도 H.264 스트림을 보내는 시험이며 실제 Mac의
    ScreenCaptureKit 구성 변경, VideoToolbox 하드웨어 인코더 재생성·복구, Retina/외장 화면과
    장시간 반복은 확인하지 않았습니다. 해당 검증은 AD-001 Mac 환경에서 필요합니다.
  - PR [#81](https://github.com/zxcv859500/Aerodesk/pull/81) 병합 근거 (2026-12-08): 최종
    head `d1d079b1e395d0b3ec22415d01f46dd69f80c776`의
    [1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/81#issuecomment-7501916702)는 정지 화면에서
    새 해상도 프레임을 보내지 못할 수 있는 P2를 발견했습니다.
    수정 후 [2차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/81#issuecomment-7502085542)와
    [3차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/81#issuecomment-7502200003)는 이를 해결했고
    추가 실행 가능한 지적이 없다고 확인했습니다. GitHub Actions PR run
    [47963621860](https://github.com/zxcv859500/Aerodesk/actions/runs/47963621860)의 Linux·Windows·macOS
    job이 모두 성공했습니다. 중복 push run `47963613715`는 quota 절약을 위해 취소했으며 검증으로
    사용하지 않았습니다. PR은 squash merge commit `581cd3051a7ee0ff47661e629057f4e07c42affa`로
    병합됐고 GitHub의 Merged 상태 및 `origin/main` head에서 확인했습니다. macOS CI는 앱 빌드와
    합성 E2E를 확인했을 뿐 실제 ScreenCaptureKit·VideoToolbox 동작을 확인하지 않았습니다.
    그러므로 AD-029와 AD-001의 실기기 기준은 계속 미완료입니다.
- [x] **AD-017 · RDP 리디렉션·관리 기능 우선순위 — 완료 (범위 결정만)**
  - AD-012의 순서를 따릅니다: paired session 기본 흐름, 명시적 텍스트 클립보드,
    다중 디스플레이, 단방향 host 오디오 순입니다. 파일·드라이브·프린터·USB 리디렉션과
    중앙 계정·역할·정책·기업형 감사는 v1에서 제외합니다. 운영 로그는 감사 기능과 동등하지 않습니다.
  - 관리 기능은 대상 조직·배포 방식·관리자 역할·로그 보존/개인정보 요구가 정해지면 별도 검토합니다.
    장치 리디렉션은 사용자 요구·위협 모델·매번의 명시적 동의·전송 제한을 먼저 결정합니다.
  - 네이티브 세션 UI의 접근성 기준은 키보드만으로 PC 선택·요청·승인·취소·종료가 가능하고,
    컨트롤 이름/역할과 세션 상태 변경을 OS 접근성 트리에 제공하며 시스템 글자 크기를 따르는 것입니다.
    AD-033~AD-035 가상 완료 기준에 host 승인/client 화면의 접근성 트리·키보드 탐색·
    상태 알림·큰 글자 검사를 추가합니다.
    VoiceOver/Narrator 실제 사용감은 플랫폼 검증으로 남으며 가상 트리 검사만으로 완료 처리하지 않습니다.
  - PR #87 병합 근거 (2026-12-08, AD-012·AD-017 범위 결정): 최종 head
    `c3991db6722c0938e6e4278bdde407fd3fba7baf`의 [8차 독립 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/87#issuecomment-7511611121)는
    실행 가능한 발견 사항이 없다고 확인했습니다. 1–7차 리뷰의 발견·수정도 PR 대화에 각각 기록했습니다.
    문서 전용 PR이라 Actions는 quota 절약을 위해 생략했고 로컬 결과를 GitHub check로 표시하지 않았습니다.
    `git diff --check`는 통과했습니다. PR은 squash merge commit
    `59f883853b38405a0bca719227cbd5578aa9c682`로 병합됐고, GitHub의 Merged 상태와 같은 SHA의
    `origin/main`을 확인했습니다.
- [ ] **AD-018 · 그래픽·텍스트 품질 및 코덱 전략 — 대기**
  - H.264 4:2:0과 RDP 그래픽 코덱의 차이를 기록했습니다. AD-005의 동일 조건
    가독성·대역폭·지연 측정 후 개선안을 결정하며, 측정 전 완료 처리하지 않습니다.

- [ ] **AD-006 · 장시간 사용과 장애 복구 — 진행 중**
  - 선행: AD-004. 장시간 켜둘 Mac과 네트워크 시험 환경이 필요합니다.
  - 완료 기준: 12시간 TURN 자격 증명 만료 전후, 서버 재시작, 네트워크 끊김/전환,
    잠자기·잠금·화면 분리와 공유 종료를 시험합니다. 자원 누적, 오래된 영상,
    남은 입력·세션 여부를 확인하고 발견한 결함을 수정 후 재검증합니다.
  - 가상 suspend/reconnect E2E 병합 (2026-12-11, [PR #105](https://github.com/zxcv859500/Aerodesk/pull/105)):
    Linux에서 host process를 `SIGSTOP`으로 중단하고 loopback signaling 경로를 끊은 뒤 복구합니다.
    stopped process 상태, host가 계속 정지된 동안 viewer의 재시도와 relay의 missing-host 응답,
    host 재인증, 새 peer의 합성 영상·오디오 디코딩, ICE 경로와 fresh TURN 자격 증명을 검사합니다.
    첫 hosted run `48735143327`은 유효한 direct 후보 `prflx/host`를 `host/host`로 단정한 assertion에서
    실패해 non-relay 검사로 수정했습니다. [최종 Actions run `48738960176`](https://github.com/zxcv859500/Aerodesk/actions/runs/48738960176)은
    head `30f22b29c53be02a92a6eb0b7c14a4fd11b8d539`에서 Linux·macOS·Windows 모두 통과했습니다.
    [1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/105#issuecomment-7613332166)의 세 발견을
    수정했고 [2차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/105#issuecomment-7613845506)는
    실행 가능한 발견 사항이 없다고 확인했습니다. `node --check scripts/e2e.mjs`, 웹 단위 26/26,
    `git diff --check`, Linux direct full E2E가 로컬에서 통과했습니다. 로컬 forced-TURN 전체 실행은
    suspend 복구와 복구 오디오 검증 뒤 planned TURN-renewal assertion에서 타이머를 관찰하지 못해
    실패했지만, final-head hosted forced-TURN E2E는 통과했습니다. PR은 squash merge commit
    `fa2839e7c3b3aeaec496b8a36c45272555d5e51e`로 병합됐습니다. 이 검증은 Linux process-level fault
    injection과 synthetic media만 다루며 실제 macOS system sleep, ScreenCaptureKit/TCC 복구,
    공용 NAT/방화벽 경로 또는 12시간 자격 증명 만료 soak은 확인하지 않습니다. AD-006은 계속 미완료입니다.
  - Cloud 가상 churn 검증 (2026-12-07): relay integration test에서 viewer를 50회
    순차 재접속·종료하고 매 회차 새 세션 ID, `peer-left`, viewer peer 제거와 room 유지 여부를
    확인합니다. 이어 host 종료 뒤 peer/room map이 비는 것을 검사합니다. 연결 제한 60회보다
    낮은 횟수로 수행한 signaling 상태 정리 시험이며 heap/RSS, 12시간 경과, TURN 프로세스,
    영상·입력, 네트워크 전환 또는 Mac 잠자기 동작은 확인하지 않습니다.
  - Linux relay lifecycle soak (2026-12-11): 전용 통합 시험에서 200개의 host/viewer 세션을 만들고
    합성 offer/answer signaling 메시지를 전달한 뒤 연결을 닫았습니다. host-first와 viewer-first 종료를 번갈아 확인하며 매 회차
    고유 session ID와 빈 peer/room/pending 상태를 검사하고, viewer-first 회차의 `peer-left` session ID와
    host-first 회차의 viewer 종료를 확인했습니다. loopback IPv4
    주소 8개를 사용해 각 주소의 접속 횟수를 기본 60회 burst 한도 이내로 유지했습니다. Go 1.27.4에서
    새 race 시험, 전체 `go test -buildvcs=false -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./...`,
    `go vet -buildvcs=false ./...`가 통과했습니다. 이 합성 signaling 시험은 장기 RSS/FD 누적, 실제 영상·입력, 운영 relay,
    네트워크 전환, 12시간 만료 또는 macOS 잠자기를 검증하지 않으며 AD-006은 계속 미완료입니다.
  - 가상 process-resource soak (2026-12-11): Linux 전용 시험을 32회 warmup 뒤 1,000회 측정으로 확장하고,
    64개 loopback 주소로 production rate limit을 유지했습니다. viewer-first/host-first 종료, session 고유성,
    `peer-left`, peer/room/pending 정리에 더해 `/proc/self/fd`, Go goroutine 수, GC 뒤 live heap을 기준선과 비교합니다.
    허용 폭은 FD +2, goroutine +4, live heap +16 MiB입니다. 첫 계측은 테스트 helper의 지연된 `t.Cleanup`이 닫힌
    클라이언트를 보관하고 host-first 클라이언트 소켓 하나가 열린 채 남는 문제를 찾아, 두 클라이언트 끝을 회차 안에
    닫고 per-cycle cleanup closure를 없앴습니다. 수정 뒤 targeted race 시험 3회, 전체 Go race suite와 `go vet`이
    통과했습니다. 이 시험은 signaling churn의 단기 Linux process 자원만 확인하며 RSS 12시간 누적, 실제 media/input,
    relay 재시작, 외부 네트워크, TURN 만료와 macOS sleep/lock/display 동작은 검증하지 않으므로 AD-006은 계속 미완료입니다.
    명령과 범위는 [AD-006 Linux relay lifecycle and resource soak](docs/validation.md#ad-006-linux-relay-lifecycle-and-resource-soak-2026-12-11)에 기록했습니다.
  - 가상 반복 TURN 갱신 soak (2026-12-11): E2E에 `E2E_TURN_RENEWAL_CYCLES=1..12`를 추가해 1분 TTL의
    자연 browser timer를 연속으로 기다리며 매 회차 새 credential fingerprint, `relay/relay`, 새 peer 영상 10프레임과
    이전 peer 종료를 확인합니다. 첫 독립 리뷰에서 지적된 45초 연결 timeout 오인식을 막기 위해 renewal timer를
    TURN username 만료 시각과 production delay 계산에 대조하고, 회차별 고유 timer token을 기록합니다. Token 발화 뒤
    생성된 replacement peer도 해당 token과 index에 연결해 이전 peer의 종료와 새 peer 연결을 확인합니다.
    Pion loopback과 Debian Coturn 4.6.1 loopback UDP에서 각각 12/12회가 통과했고,
    timer 예약은 약 53–54초, 실제 대기는 약 52–54초로 각 예약값보다 2초 이상 짧아지지 않았습니다.
    해당 회차 replacement peer에서 매번 영상 10프레임 이상을 확인했습니다. 합성 영상은 Pion에서 총 127프레임,
    Coturn에서 129프레임을 디코딩했고 Coturn 경로는 `relayProtocol=udp`였습니다. 이는 약 11분의 연속 재인증·peer 교체 가속 시험이며,
    실제 12시간 자원 누적·만료 기간, 4.19.2 Docker 이미지, macOS sleep/lock/display 또는 운영 외부망을 검증하지 않아
    AD-006은 계속 미완료입니다. 상세 결과는
    [AD-006 짧은 TTL 반복 TURN 갱신 soak](docs/validation.md#ad-006-짧은-ttl-반복-turn-갱신-soak-2026-12-11)에 있습니다.
  - PR [#108](https://github.com/zxcv859500/Aerodesk/pull/108) 병합 기록 (2026-12-11): 최종 head
    `2b0935c4dfaed7d2e524547c0e5a32ac70a2e28a`의 1차 리뷰에서 timer 오인식·회차 신호 귀속 문제를 찾아 수정했습니다
    ([1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/108#issuecomment-7617868597)). 같은 독립 리뷰어의
    재리뷰는 해당 수정이 문제를 해결했고 추가 실행 가능한 지적이 없다고 확인했습니다
    ([재리뷰](https://github.com/zxcv859500/Aerodesk/pull/108#issuecomment-7617931862)). `node --check scripts/e2e.mjs`,
    `git diff --check`, 웹 단위 26/26 및 Pion/Coturn 4.6.1 각 12/12회 로컬 검증이 통과했습니다. GitHub Actions는
    quota 절약을 위해 건너뛰었고 status check로 표시하지 않았습니다. PR은 squash merge commit
    `c7af482477566ebccd88e7920fb4afd6f8aee728`로 병합됐으며 GitHub의 Merged 상태와 `origin/main` ancestry에서
    같은 SHA를 확인했습니다. Docker Coturn 4.19.2, 실제 12시간 만료, 운영 외부망, macOS sleep/lock/display는
    확인하지 않아 AD-006은 계속 미완료입니다.
  - PR [#99](https://github.com/zxcv859500/Aerodesk/pull/99) 병합 기록 (2026-12-11): 최종 head
    `c823255c5f534790df117fa8a9a874b0e3c374ac`의 1차 리뷰는 viewer-first `peer-left` 검사와 host-first viewer 종료의
    문서 표현을 맞추도록 지적했습니다. 재리뷰에서 회차 순서, 합성 signaling payload와 SDP의 구분, 중복 단어를
    바로잡았고 3차 리뷰는 추가 지적 없음을 확인했습니다 ([1차](https://github.com/zxcv859500/Aerodesk/pull/99#issuecomment-7607992535),
    [2차](https://github.com/zxcv859500/Aerodesk/pull/99#issuecomment-7608047986),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/99#issuecomment-7608085824)). Go 1.27.4의 targeted race 시험 3회,
    전체 Go race suite, `go vet`이 통과했습니다. Actions runs `48700457105`, `48700922229`, `48701325273`,
    `48701520496`은 quota 절약을 위해 취소했고 검증으로 세지 않았습니다. PR은 squash merge commit
    `9b05279ecec0eb6c924d88054f515411a7f04771`로 병합됐고 GitHub Merged 상태와 `origin/main` ancestry에서 확인했습니다.
    장시간 자원·12시간 TURN·실제 네트워크·Mac 절전 기준은 남아 AD-006은 미완료입니다.
  - Cloud signaling/input fault injection (2026-12-07): 합성 영상 E2E에서 KeyB keydown 뒤
    viewer signaling WebSocket을 닫았습니다. 시험용 telemetry ID로 viewer의 명시적 release 전송과
    host 수신을 peer teardown release와 구별했습니다. direct `host/host`와 forced TURN `relay/relay`
    모두 viewer release는 host peer 종료 전에 도착하지 않았지만, host peer teardown에서 별도의
    untagged `release`가 발생하고 viewer가 자동 재인증·새 peer 영상 및 보기 전용 상태로 복구됐습니다.
    두 경로는 각각 70·72개 합성 640×360 프레임을 디코딩하고 재접속 뒤 5개 복구 프레임을 받았습니다.
    `npm --prefix web test` 12/12도 통과했습니다. 이는 로컬 synthetic/browser/Go host 검증이며
    native CGEvent가 실제 눌린 OS 키를 해제하는지, 장시간 실행, 실제 네트워크 전환·12시간 TURN
    만료 또는 Mac 잠자기를 검증하지 않습니다.
  - Cloud 활성 relay 재시작 (2026-12-07): viewer가 연결된 동안 로컬 relay 프로세스를 종료하고
    같은 포트에서 재기동했습니다. direct `host/host`와 forced TURN `relay/relay` 모두 viewer의
    자동 WebSocket 복구·새 peer 협상, host 자동 재인증·재협상과 재시작 뒤 새 peer 영상 5프레임을
    확인했습니다. 두 차례 실행에서 합성 640×360 총 영상은 direct 67·70프레임, TURN 70·75프레임을
    디코딩했고 매 실행 TURN credential fingerprint가 바뀌었습니다. 이는 Cloud의 local process
    fault injection이며 실제 운영 서버·네트워크 패킷 손실·장시간 자원 누적·12시간 만료·Mac 잠자기
    검증은 아닙니다.
  - PR #77 리뷰 발견 수정 및 가상 검증 (2026-12-07): relay 재시작 뒤 viewer가 host보다 먼저
    재등록하면 `authentication failed`를 받아 영구 종료하던 경합을 수정했습니다. 이전 연결에서
    재접속 중인 viewer의 `authentication failed`/`session unavailable`은 최대 3회 backoff 안에서
    재시도하고, 초기에 연결된 WebSocket의 error/close도 복구 경로로 보냅니다. 단위 테스트가
    초기 오류·알 수 없는 relay 오류와 재시도 예산 경계를 확인합니다. E2E는 viewer의 첫 1초
    재시도 timer를 보류하고 relay를 재기동합니다. viewer의 `authentication failed` 응답을
    관찰할 때까지 테스트용 TCP 게이트가 host signaling handshake를 막아 등록 순서를 고정합니다.
    게이트를 연 뒤 host 재인증·재협상과 viewer 새 peer 영상 5프레임을 확인했습니다. direct와
    forced TURN 모두 이 순서가 통과했습니다. 별도 synthetic WebSocket error/close도 복구하고
    각 경로에서 5프레임을 디코딩했습니다. Docker Go 1.27에서 `go test -race ./...`,
    `go vet ./...`, 최신 임베드 웹 앱 빌드가 통과했고 웹 단위 테스트는 13/13입니다. 최종 E2E는
    direct `host/host`와 forced TURN `relay/relay` 각각 합성 640×360 영상 72프레임을
    디코딩했습니다. 두 경로 모두 재시작 viewer release는 host teardown 전에 전달되지 않았고,
    TURN 자격 증명 fingerprint 변경과 local TURN fixture 재시작 뒤 5프레임도 확인했습니다.
    이는 Cloud의 합성 영상·로컬 relay/TURN·브라우저 fault injection입니다. 실기기 입력, 실제
    외부망 전환/패킷 손실, 운영 relay, 장시간 자원 누적, 12시간 만료와 Mac 잠자기는 확인하지 않아
    AD-006은 미완료로 유지합니다.
  - 현재 제한: TURN 자격 증명의 무중단 갱신은 구현되지 않아 재접속이 필요합니다. 일반 browser room
    viewer는 relay 후보를 사용할 때 만료 전 계획 재접속으로 갱신하며, 실제 12시간 만료 전후는 검증하지 않았습니다.
  - PR [#72](https://github.com/zxcv859500/Aerodesk/pull/72) merge 기록: 최종 head `44db892a26a16fd04c5ceb41bac2a914af465501`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/72#issuecomment-7494262967)는 50회 연결 churn 테스트와 TODO 경계를 검토해 실행 가능한 지적 없음으로 확인했습니다. Docker `go test -race ./internal/relay -run TestViewerReconnectChurnReleasesRelayResources -count=5`, `go test -race ./...`, `go vet ./...`가 통과했고, PR run [47905237182](https://github.com/zxcv859500/Aerodesk/actions/runs/47905237182)의 Linux·Windows·macOS job도 모두 성공했습니다. 중복 push run [47904795488](https://github.com/zxcv859500/Aerodesk/actions/runs/47904795488)은 Linux·Windows 성공, macOS는 PR run 완료 후 quota 절약을 위해 취소했습니다. 필수 체크는 설정되지 않았습니다. PR #72는 squash merge commit `d2602e3f8b9ed516775353f66de481c77135d58d`로 병합됐고 `origin/main`에서 확인했습니다. 12시간 장기 실행, heap/RSS 누적, TURN·외부망·영상/입력·Mac 잠자기 동작은 계속 미검증입니다.

  - PR #76 병합 근거 (2026-12-07): head `1f1e7fb9f83ab8a4edd2fd69566e1284187fbefa`의 [첫 리뷰](https://github.com/zxcv859500/Aerodesk/pull/76#issuecomment-7497483298)는 일반 `release` 이벤트 개수로 viewer 메시지와 peer teardown을 구분하지 못한 점을 지적했습니다. [같은 리뷰어의 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/76#issuecomment-7497713960)는 telemetry ID로 viewer release 전송·수신과 untagged teardown release를 분리한 수정을 확인해 실행 가능한 추가 지적이 없다고 했습니다. PR run [47930751159](https://github.com/zxcv859500/Aerodesk/actions/runs/47930751159)은 Linux·Windows 성공 후 macOS job을 취소했으며 검증 근거로 세지 않았습니다. 동일 최종 head의 push run [47930740898](https://github.com/zxcv859500/Aerodesk/actions/runs/47930740898)은 Linux·macOS·Windows job 모두 성공했습니다. 필수 branch checks는 설정되지 않았습니다. 로컬 웹 단위 12/12, direct `host/host` 70프레임, forced TURN `relay/relay` 72프레임 E2E가 통과했고 두 경로에서 viewer의 telemetry-tagged release는 peer teardown 전에 도착하지 않았지만 host teardown의 별도 `release`는 관찰됐습니다. PR #76은 squash merge commit `d8064043191ce91cb6929d0555c095afee4d7539`로 병합됐고 GitHub Merged 상태 및 `origin/main` ancestry에서 확인했습니다. 실제 macOS CGEvent로 OS 키 해제, 외부 네트워크 변경, 장시간 자원 누적, 12시간 TURN 만료와 잠자기 검증은 계속 미완료입니다.

  - PR #77 병합 근거 (2026-12-07): 최종 head `f501f719eb391d643891f9c5a0c2e6196a67dc7f`에 대해
    [1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/77#issuecomment-7498142324)가 viewer-first
    재접속에서 host 미등록 오류가 종료 처리되는 P1을 발견했습니다. [2차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/77#issuecomment-7498945017)는
    재시도 수정은 확인했지만 E2E 순서 경합을 P2로 지적했습니다. 테스트용 TCP 게이트로 host
    signaling을 viewer 오류 관찰 뒤까지 보류했고, [3차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/77#issuecomment-7498967525)는
    수정된 순서와 경계에 추가 발견 사항이 없다고 확인했습니다. 최종 PR Actions run
    [47940380277](https://github.com/zxcv859500/Aerodesk/actions/runs/47940380277)의 Linux·macOS·Windows
    job 모두 성공했습니다. 중복 push run [47940366446](https://github.com/zxcv859500/Aerodesk/actions/runs/47940366446)은
    quota 절약을 위해 취소했고 그 취소 결과는 검증으로 세지 않았습니다. 필수 checks는 설정되지
    않았습니다. Docker Go 1.27 빌드, `go test -race ./...`, `go vet ./...`, 웹 단위 13/13과 direct/
    forced-TURN E2E(각 72개 합성 640×360 프레임, viewer-first 오류 후 host 재인증과 영상 5프레임)가
    통과했습니다. PR #77은 squash merge commit `031fd2b39d7633a6e468533865346b615bd404a7`로
    병합됐고 GitHub merged 상태와 `origin/main`에서 같은 SHA 및 ancestry를 확인했습니다.
    운영 relay, 실제 외부망 전환/패킷 손실, 실기기 입력, 장시간 자원 누적, 12시간 TURN 만료와
    Mac 잠자기는 미검증이므로 AD-006은 계속 진행 중입니다.
  - PR [#101](https://github.com/zxcv859500/Aerodesk/pull/101) 병합 기록 (2026-12-11): 최종 head
    `2e78a4e879976e0f92b0fa3c467b21ebaf8fe56e`의 독립 리뷰는 실행 가능한 발견 사항이 없음을 확인했습니다
    ([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/101#issuecomment-7610103118)). GitHub Actions
    [run 48715238592](https://github.com/zxcv859500/Aerodesk/actions/runs/48715238592)의 Linux·Windows·macOS
    job이 모두 성공했습니다. Docker Go 1.27.4 로컬 검증에서도 반복 targeted race soak, 전체 Go race suite,
    `go vet ./...`가 통과했습니다. PR은 squash merge commit
    `58c638073fe38f96040ccad1494c91e64760acc8`로 병합됐고 같은 SHA를 `origin/main`에서 확인했습니다.
    이 가상 Linux 자원 soak은 12시간 RSS, media/input, relay 재시작, 외부 네트워크, TURN 만료나 macOS
    sleep/lock/display 동작을 검증하지 않으므로 AD-006은 계속 미완료입니다.

- [ ] **AD-008 · 일반 배포용 코드 서명·공증과 신뢰 — 외부 환경 필요**
  - 필요한 환경: Apple Developer 계정과 Developer ID 서명·공증용 자격 증명, Windows 설치 파일용 Authenticode 서명 인증서.
  - 완료 기준: macOS 앱/DMG를 서명·공증하고 Windows 설치 프로그램을 서명한 뒤 깨끗한 Mac·Windows 계정에서 설치와 첫 실행을 확인합니다. 자격 증명은 저장소에 넣지 않습니다.
  - 현재 상태: CI에서 ad hoc 서명한 Mac 개발용 DMG와 서명되지 않은 Windows 설치 프로그램을 생성·가상 설치 시험합니다. 정식 서명·공증은 미실행입니다.
  - 수동 서명 workflow: [signed-distribution.yml](.github/workflows/signed-distribution.yml)은 main에 포함된 tag를 골라 빌드하고,
    `distribution-signing` Environment secrets로 macOS 서명·공증과 Windows Authenticode 서명을 수행하도록 추가했습니다.
    설정 방법은 [정식 배포 서명 안내](docs/signing.md)입니다. 이 Cloud 실행에서는 서명 자격 증명을 사용할 수 없어
    signed workflow를 실행하지 않았으며, 실제 서명·공증과 신뢰 확인은 미완료입니다.
  - PR [#98](https://github.com/zxcv859500/Aerodesk/pull/98) 병합 기록 (2026-12-11): 최종 head
    `e5d656b6f5af7d2234ecfe0c725a21c62b41015d`의 1차 독립 리뷰에서 signed Windows installer 수명주기 시험이
    unsigned 파일을 사용한다는 지적과 Windows Go 빌드 출력 디렉터리·실패 처리 누락을 발견해 수정했습니다.
    같은 리뷰어의 재리뷰는 추가 실행 가능 지적 없음으로 확인했습니다 ([1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/98#issuecomment-7607518889),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/98#issuecomment-7607585589)). YAML 구조·secret 경계·빌드 경로 정적 확인,
    Bash 구문 및 `git diff --check`가 통과했습니다. Actions runs `48696470833`, `48697528469`, `48697908614`는
    quota 절약을 위해 취소했고 검증 성공으로 세지 않았습니다. PR은 squash merge commit
    `1cd59ccd52c12e8f82c6f204e571a3151cced76d`로 병합됐고 GitHub Merged 상태와 `origin/main`에서 같은 SHA를
    확인했습니다. workflow 추가는 서명 수행 결과가 아니므로 실제 서명·공증·OS 신뢰 확인 전까지 AD-008은 미완료입니다.
  - tag source 일관성 후속 (2026-12-11): macOS·Windows sign job이 dispatch 때의 `github.sha` 대신
    `validate-source`가 선택한 tag에서 해석한 commit SHA를 checkout하도록 고쳤습니다. 이제 네 build/sign job이
    artifact source와 같은 commit의 build/lifecycle scripts를 사용합니다. PyYAML workflow 구조 검사에서 네 checkout ref,
    job dependency, signing Environment·secret 경계를 확인했고 Bash 구문 검사와 `git diff --check`도 통과했습니다.
    PR [#110](https://github.com/zxcv859500/Aerodesk/pull/110)의 최종 head `c45f7541599316539b9a678b52cdd64b5cc19cfc`는
    [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/110#issuecomment-7619253889)에서 실행 가능한 지적이 없다고 확인했습니다.
    squash merge commit `ff29950c72a1e4592f29d4e0f04a4e94816b4fa9`의 GitHub Merged 상태와 `origin/main` ancestry를 확인했습니다.
    quota-free 정적 검증 결과만 사용했고 GitHub Actions status/run은 만들지 않았습니다. 서명 자격 증명이 없어 workflow 실행·서명·공증·OS trust는 확인하지 않았으며 AD-008은 미완료입니다.

- [x] **AD-021 · 컨테이너 빌드 인증서 검증 — 완료**
  - 발견: 가상환경에서 docker build -f deploy/Dockerfile . 실행 시 Go builder가
    proxy.golang.org 인증서를 검증하지 못해 go mod download가 실패했습니다.
  - 결과: golang:1.27-bookworm에 ca-certificates가 이미 있지만, Cloud의
    네트워크 프록시 CA가 컨테이너에 전달되지 않아 go mod download가 실패했습니다.
    --network=host에서도 동일했습니다.
  - 판정: TLS 검증을 끄거나 비밀 CA를 저장소에 넣는 수정은 하지 않았습니다.
    2026-12-04 M2 Mac의 Docker Desktop 29.7.2에서 일반 Docker 빌드 재검증을
    완료했습니다. 동일 Cloud 프록시 환경의 CA 전달은 별도 환경 문제로 기록합니다.
  - 원인 분리: 호스트의 승인된 CA bundle을 컨테이너에 읽기 전용으로 주입한
    go mod download는 통과했습니다. 따라서 저장소 의존성이나 Go 모듈 자체가
    아니라 Cloud 프록시 CA 전달이 원인입니다.
  - 가상 회귀: Go 프로토콜 퍼징 5초, 합성 WebRTC 직접 경로 3회, 강제 TURN
    경유 3회를 통과했습니다.
  - PR 통합 회귀: PR #1~#7 변경을 임시 통합 트리에서 Go race 전체,
    Go vet, 브라우저 단위 11/11, 프로토콜 퍼징 5초(114,601회), 직접 경로
    3회와 강제 TURN 경로 3회를 통과시켰습니다. Compose 정적 설정도 더미
    비밀값·문서용 IP로 통과했습니다.
  - 실행환경 분리: 통합 트리에서 첫 E2E가 릴레이 대기 시간 초과한 것은 새
    worktree에 CI가 만드는 build/aerodesk-engine·turn-fixture가 없었기 때문이며,
    두 바이너리를 먼저 빌드한 뒤 동일 시험을 재실행해 통과했습니다.
  - 로컬 Docker 재검증: `docker build --progress=plain -f deploy/Dockerfile
    -t aerodesk-ad021 .` 통과. `go mod download`와 정적 Go 빌드가 완료됐고,
    이미지 컨테이너의 `/healthz`가 `ok`, `/`가 웹 앱 HTML을 반환했습니다.
    검증 컨테이너는 종료·삭제했습니다. Cloud 프록시 CA가 제공되지 않는 원래
    가상환경에서의 빌드 성공을 의미하지는 않습니다.
  - Cloud 후속 확인 (2026-12-07): Docker 29.9.2에서 동일한
    `docker build --progress=plain -f deploy/Dockerfile -t aerodesk-goal-local .`를
    다시 실행해 `go mod download` 단계의 `x509: certificate signed by unknown
    authority` 실패를 재현했습니다. 저장소나 Dockerfile에 TLS 우회·비밀 CA를
    넣지 않고, `golang:1.27-bookworm` 컨테이너에 호스트의 승인된
    `/etc/ssl/certs/ca-certificates.crt`를 읽기 전용으로 주입해
    `go mod download`, `go test -race ./...`, `go vet ./...`를 실행했으며 모두
    통과했습니다. 이 결과는 Cloud 프록시 CA 전달 원인을 재확인한 Linux 검증이며,
    macOS/Windows 네이티브 동작·실제 서버·외부망 검증을 의미하지 않습니다.
  - 병합 근거: PR [#34](https://github.com/zxcv859500/Aerodesk/pull/34)의 head
    `23fb402b45fe414b80820f650821c642ef3ae59b`에서 독립 리뷰 결과 발견 사항
    없음을 확인했고, GitHub Actions run
    [47778291857](https://github.com/zxcv859500/Aerodesk/actions/runs/47778291857)의
    `engine-and-viewer`, `windows-and-viewer`, `macos-build`가 모두 성공했습니다.
    PR은 `cd9301889b67cf6eda0a24cf6c76d08644207444`로 병합되었고
    `origin/main`에서 같은 merge commit을 확인했습니다.

- [x] **AD-023 · Windows/macOS CI 검증 — 완료**
  - PR head `f2600f7`의 GitHub Actions PR 실행
    [47263950734](https://github.com/zxcv859500/Aerodesk/actions/runs/47263950734)에서
    `engine-and-viewer`, `macos-build`, `windows-and-viewer` 세 job이 모두 성공했습니다.
    Windows Go race/vet·브라우저 테스트·직접/TURN 합성 WebRTC E2E와 `.exe` 경로,
    macOS 앱 빌드를 확인했습니다.
  - Azure Pipeline 정의는 추가했지만 Azure DevOps 프로젝트에 연결하지 않아 실행하지
    않았습니다. GitHub Actions 결과가 AD-023의 완료 기준을 충족합니다.
  - 범위: CI는 OS·컴파일·합성 영상·브라우저 경로를 검증했습니다. ScreenCaptureKit TCC,
    실제 VideoToolbox 하드웨어 인코더, CGEvent 권한, RDP 실측과 외부망은 검증하지
    않으며 AD-001·AD-002·AD-004·AD-005에 남아 있습니다.

- [x] **AD-024 · macOS SDK 선택과 빌드 재현성 — 완료**
  - 발견: Mac의 기본 CLT 27.2 SDK에서 SwiftUI `@State`를 컴파일할 때
    `SwiftUIMacros.StateMacro` 플러그인을 찾지 못해 `./scripts/build-macos.sh`가
    실패했습니다. CLT 26.5 SDK에서는 앱 빌드와
    `codesign --verify --deep --strict`가 통과합니다.
  - 수정: 빌드 스크립트가 `AERODESK_MACOS_SDK`를 받아 SwiftPM의 `--sdk`와
    `SDKROOT`에 같은 SDK를 사용합니다. 지정하지 않아도 설치된 검증 SDK
    `MacOSX26.5.sdk`를 먼저 찾고, 없을 때만 `xcrun`의 현재 SDK를 선택합니다.
    설치되지 않은 명시 경로는 즉시 오류로 알립니다.
  - Mac 검증 (2026-12-04): Apple M2 (Mac14,2), macOS 27.2.1, CLT 27.2.0,
    Swift 6.4.2. `xcrun` 기본 SDK는 `MacOSX27.2.sdk`였고, SDK를 지정하지 않은
    기본 `./scripts/build-macos.sh`가 설치된 `MacOSX26.5.sdk`를 자동 선택해
    완료했습니다. 앱은 arm64이며 최소 macOS 14.0으로 빌드됐고,
    `codesign --verify --deep --strict dist/AeroDesk.app`도 통과했습니다.
  - 비차단 경고: `H264Encoder.swift`의 `Optional<AnyObject>` 포인터 경고와 CLT의
    두 linker search path 경고가 출력됐지만 앱 빌드와 서명 검증에는 영향이 없었습니다.
  - 범위: 이 결과는 SDK 선택·앱 빌드·ad hoc 서명 검증입니다. CLT 27.2 SDK 자체의
    `SwiftUIMacros` 플러그인 문제는 해결된 것으로 판정하지 않습니다. ScreenCaptureKit,
    TCC 권한, 하드웨어 VideoToolbox, CGEvent 입력은 AD-001/AD-002에서 검증합니다.
  - CI: PR head `15c408f`의 GitHub Actions run `47247603713`에서
    `engine-and-viewer`와 `macos-build`가 성공했습니다.

- [x] **AD-025 · 전용 네이티브 클라이언트 아키텍처 조사 — 완료**
  - 요구사항: Windows RDP처럼 전용 앱에서 등록된 Mac 장치 목록을 보고 장치를
    선택해 세션을 시작합니다. 브라우저 viewer·Chrome loopback은 이 요구사항의
    완료 증거로 사용하지 않습니다.
  - 결론: 기존 H.264 RTP, ICE/TURN, WebRTC `control` 데이터 채널, 입력·클립보드
    메시지의 bounded 계약과 초기 제품의 host당 단일 세션 정책은 공통 transport/
    session 정책으로 재사용할 수 있습니다. 현재 relay의 room/token bearer,
    브라우저 Origin 전제, 탭 메모리 PC 목록, 임시 viewer 인증 구현은 native
    client 제품 계약으로 그대로 재사용할 수 없습니다.
  - 필요한 변경: 장치 디렉터리와 presence, OS 보안 저장소를 사용하는 공개키
    pairing·취소, native client handshake/protocol version, 세션 요청·승인·취소·
    재접속 수명주기, Windows/macOS별 UI·렌더러 adapter를 후속 작업으로
    분리했습니다. 기존 세션 ID 격리와 입력 release 불변식도 유지해야 합니다.
  - 완료 기준: 재사용 가능/불가 영역, 인증·세션·UI 변경 범위, 구현 순서, 브라우저
    검증의 한계가 [전용 네이티브 클라이언트 아키텍처](docs/native-client-architecture.md)에
    기록되어 있습니다. 이 항목의 완료는 설계 완료이며 native app 구현·RDP 동등성·
    Windows/macOS 실기기·외부망 검증 완료를 의미하지 않습니다.
  - 미완료 후속: 실제 장치 identity/pairing, native signaling/client transport,
    Windows/macOS 전용 앱, 외부망·권한·입력·성능 검증은 별도 작업으로 생성해
    각각 독립 PR에서 완료해야 합니다.
  - 병합 근거: PR [#32](https://github.com/zxcv859500/Aerodesk/pull/32)의 최신
    head `d4d829ed33735a34c5ff0f40910a8df6084169d6`에서 독립 리뷰 재리뷰 결과
    발견 사항 없음을 확인했고, GitHub Actions run
    [47775720690](https://github.com/zxcv859500/Aerodesk/actions/runs/47775720690)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR은
    `6399fb2711d0b1ebffde967d8a188eb048d002da`로 병합되었고 `origin/main`에서
    같은 merge commit을 확인했습니다.

- [x] **AD-010 · PC 목록·연결 정보 저장 범위 결정 — 완료 (설계 결정만)**
  - 결정: 브라우저 viewer의 PC 목록과 room/token은 탭 메모리에만 둡니다. 새로고침·탭
    종료 뒤에는 다시 입력하며, bearer 자격 증명은 브라우저 영구 저장소에 기록하지 않습니다.
    viewer에는 OS 보안 저장소 bridge가 없고, 같은 출처의 JavaScript가 브라우저 저장소의
    bearer 값을 읽을 수 있기 때문입니다.
  - 등록 흐름: 현재는 host가 만든 세션 링크를 수동 입력합니다. 앞으로 native client는
    짧은 만료·1회 사용 pairing code와 host 승인으로 장치 키를 등록하고, 명시적 취소를
    제공합니다. native 개인키는 macOS Keychain/Windows CNG·자격 증명 저장소에 두고 서버에는
    공개키·장치 ID·승인된 pair 관계·presence·취소 상태만 저장합니다. 계정이나 client 간 동기화는
    AD-011에 따라 초기 범위에 포함하지 않습니다.
  - 완료 기준과 범위: [네이티브 클라이언트 아키텍처](docs/native-client-architecture.md)의
    AD-010 저장 결정입니다. 이는 브라우저 목록의 영구 저장, native 앱, OS 보안 저장소,
    계정이나 pairing API가 구현되었다는 뜻이 아닙니다. 그 구현은 AD-027에 분리했습니다.
  - 가상 확인: `scripts/e2e.mjs`가 수동 credential 입력, session-link 입력, URL hash의 세
    경로를 검사합니다. localStorage·sessionStorage·IndexedDB·Cache Storage와 cookie jar에
    데이터가 없는지 확인하고, dialog 입력란 clear, hash/브라우저 기록에서 credential 제거,
    reload 뒤 PC 목록 소실을 검사합니다. 직접 경로 `host/host`와 강제 TURN 경로 `relay/relay`
    E2E에서 직접 경로 62프레임, 강제 TURN 경로 60프레임의 640×360 합성 영상을
    디코딩하며 검사를 통과했습니다. 이 검사는
    브라우저 저장 경계이며 OS 보안 저장소나 장치 등록 완료 증거가 아닙니다.
  - 병합 근거: PR [#46](https://github.com/zxcv859500/Aerodesk/pull/46)의 최신 head
    `15f06a52b014315cc6db7597a79b9f5cd77c4522`를 독립 재리뷰했고 [리뷰 코멘트](https://github.com/zxcv859500/Aerodesk/pull/46#issuecomment-7483912202)에서
    앞선 발견 사항 수정 및 추가 실행 가능한 발견 사항 없음을 확인했습니다. GitHub Actions
    runs [47832813889](https://github.com/zxcv859500/Aerodesk/actions/runs/47832813889)와
    [47832831113](https://github.com/zxcv859500/Aerodesk/actions/runs/47832831113)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR은 squash merge commit
    `3537d0298d5e0ffb42ee1bd773a80b6eb388aee5`로 병합되었고, `origin/main`에서 같은
    merge commit을 확인했습니다.
  - PR #47 문서 근거: head `9bd5fb905f24c37037e65b7652abd503f6752cda`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/47#issuecomment-7484139770)는
    근거 링크와 설계 한계가 일치하고 추가 발견 사항이 없다고 확인했습니다. PR-triggered
    Actions run [47834663560](https://github.com/zxcv859500/Aerodesk/actions/runs/47834663560)의
    Linux·Windows·macOS job은 모두 성공했습니다. PR은 squash merge commit
    `8608c7c1dd4194c6018286e446e763d40f06ce17`로 병합되었고 같은 SHA를 `origin/main`에서
    확인했습니다.
  - 추가 가상 검증 발견: 동일 head의 별도 push-triggered run
    [47834607980](https://github.com/zxcv859500/Aerodesk/actions/runs/47834607980)에서
    macOS forced-TURN E2E가 dialog 입력 clear를 동기적으로 즉시 확인하다 실패했습니다.
    `close` 이벤트 핸들러가 비우기 전에 테스트가 값을 읽을 수 있어 생기는 assertion race로
    분리했으며, 재현·수정 항목을 AD-028에 등록했습니다. 이 실패는 브라우저 입력값 영구 저장을
    관찰한 것이 아니며, PR-triggered run에서는 같은 검사가 통과했습니다. 실패 job 재실행도
    통과해 run의 최종 Linux·Windows·macOS job은 모두 성공했습니다. 첫 시도에서 드러난
    동기화 race는 AD-028에서 보완합니다.

- [x] **AD-028 · 브라우저 credential clear E2E 동기화 — 완료**
  - 발견: macOS forced-TURN E2E에서 `#save-pc` 클릭 직후 입력 clear를 즉시 읽어
    dialog의 비동기 `close` 핸들러보다 앞서 실행될 수 있습니다. 테스트가 clear 완료를 기다리도록
    동기화해 transient race를 제거합니다.
  - 완료 기준: 수동 credential과 session-link 입력 clear를 명시적으로 기다리는 검사로 바꾸고,
    Cloud Linux direct 및 forced-TURN E2E를 반복 실행합니다. PR Actions의 Linux·Windows·macOS
    합성 경로도 통과해야 합니다. 이는 실기기 입력, OS 보안 저장소 또는 외부망 검증이 아닙니다.
  - Cloud Linux 가상 검증 (2026-12-07): Go 1.27 Docker에서 `go vet ./...`,
    `go test -race ./...`, engine·TURN fixture 빌드가 통과했습니다. `npm --prefix web test`
    11/11, `node --check scripts/e2e.mjs`, direct `npm run test:e2e` 2회,
    `E2E_TURN=1 npm run test:e2e` 2회, `scripts/test-turn-tls.sh`가 모두 통과했습니다.
    E2E는 합성 H.264와 로컬 relay를 사용하며 Mac 캡처나 외부 peer를 검증하지 않습니다.
  - PR Actions 검증: head `b95401e1302462d36c162100be533c85bbf99c1a`의 독립 리뷰
    ([코멘트](https://github.com/zxcv859500/Aerodesk/pull/69#issuecomment-7492842808))에서
    실행 가능한 발견 사항이 없었습니다. PR-triggered run
    [47895514867](https://github.com/zxcv859500/Aerodesk/actions/runs/47895514867)과
    같은 head의 push-triggered run
    [47895451862](https://github.com/zxcv859500/Aerodesk/actions/runs/47895451862)에서
    Linux·Windows·macOS job이 모두 성공했습니다. 합성 경로 검증 완료이며, 실기기 입력,
    OS 보안 저장소, Mac 화면 캡처와 외부 peer 검증은 이 작업의 완료 범위에 포함되지 않습니다.
  - 병합 근거: 문서 후속 PR [#48](https://github.com/zxcv859500/Aerodesk/pull/48)의 head
    `afdae65f326e2ec66c067194622ccc367000a14d`에서 독립 리뷰([코멘트](https://github.com/zxcv859500/Aerodesk/pull/48#issuecomment-7484740567))는
    PR #47 merge 기록과 AD-028 설명에 추가 발견 사항이 없다고 확인했습니다. GitHub Actions
    runs [47839065264](https://github.com/zxcv859500/Aerodesk/actions/runs/47839065264)와
    [47839076958](https://github.com/zxcv859500/Aerodesk/actions/runs/47839076958)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #48은 squash merge commit
    `e310d0ade1e812e0c56deaccc5ad2556d3bb3caf`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #49 merge 기록: head `e915ee498cabe790c688a676ab78274654a44fcc`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/49#issuecomment-7485056231)는
    PR #48 근거와 merge SHA가 일치한다고 확인했습니다. GitHub Actions runs
    [47841164773](https://github.com/zxcv859500/Aerodesk/actions/runs/47841164773)와
    [47841194314](https://github.com/zxcv859500/Aerodesk/actions/runs/47841194314)의
    Linux·Windows·macOS job은 최종적으로 모두 성공했습니다. PR-triggered run의 macOS job은
    queue 대기 후 취소되어 재실행했으며, 재실행은 통과했습니다. PR #49는 squash merge commit
    `9e479318bf44b00f2421011a5b095f309f9de298`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #50 merge 기록: head `788072f24a225df6480b80aa447b7f0069307275`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/50#issuecomment-7485728272)는
    PR #49 근거와 AD-028 pending 상태를 확인했습니다. GitHub Actions runs
    [47845570255](https://github.com/zxcv859500/Aerodesk/actions/runs/47845570255)와
    [47845598997](https://github.com/zxcv859500/Aerodesk/actions/runs/47845598997)의
    Linux·Windows·macOS job은 모두 성공했습니다. PR-triggered run의 macOS job은 queue 대기
    후 취소되어 재실행했고, 재실행이 통과했습니다. PR #50은 squash merge commit
    `e03e6f1d2310310065b3e3efaaf50fce36a3ad77`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #51 merge 기록: head `9c2833e83e04f356536c9ba7864284d9c91c8624`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/51#issuecomment-7486315377)는
    PR #50의 리뷰·병합 근거와 AD-028 pending 상태가 맞다고 확인했습니다. PR-triggered
    Actions run [47850030068](https://github.com/zxcv859500/Aerodesk/actions/runs/47850030068)의
    Linux·Windows·macOS job이 모두 성공했습니다. 중복 push-triggered run
    [47849990706](https://github.com/zxcv859500/Aerodesk/actions/runs/47849990706)은 merge 시점에
    Linux·Windows가 성공했고 macOS가 queue 상태였습니다. PR #51은 squash merge commit
    `3679cde99dd9db741518ff39bc482d4e8237d785`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #52 merge 기록: head `105f601514dd4987fc3e85db234d5ed80230be71`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/52#issuecomment-7486602787)는
    PR #51 merge 기록의 정확성과 AD-028 pending 상태를 확인했습니다. GitHub Actions runs
    [47851947036](https://github.com/zxcv859500/Aerodesk/actions/runs/47851947036)와
    [47851990307](https://github.com/zxcv859500/Aerodesk/actions/runs/47851990307)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #52는 squash merge commit
    `50beb1bd029774cd4c993276cd25108f3ca5c94c`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #53 merge 기록: head `4f7a0857ee9b04aaee7203fa2072f148b96346f6`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/53#issuecomment-7486874086)는
    PR #52 근거와 AD-028 pending 상태가 맞다고 확인했습니다. PR-triggered Actions run
    [47853880794](https://github.com/zxcv859500/Aerodesk/actions/runs/47853880794)의
    Linux·Windows·macOS job은 모두 성공했습니다. 중복 push-triggered run
    [47853839814](https://github.com/zxcv859500/Aerodesk/actions/runs/47853839814)은
    Windows·macOS가 성공했고 Linux가 `setup-go` 단계에서 진행 중이었습니다. PR #53은 squash
    merge commit `f86c5149b5fdb54c62e13a6fb57aa65b8566d186`로 병합되었고, `origin/main`에서
    같은 SHA를 확인했습니다.
  - PR #54 merge 기록: head `e92863027887b2d4e6780caf51089ffcfdacec98`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/54#issuecomment-7487154602)는
    PR #53 근거와 AD-028 pending 상태에 추가 발견 사항이 없다고 확인했습니다. GitHub Actions
    runs [47855376434](https://github.com/zxcv859500/Aerodesk/actions/runs/47855376434)와
    [47855411711](https://github.com/zxcv859500/Aerodesk/actions/runs/47855411711)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #54는 squash merge commit
    `f6d4d1c8fe0068ac488af2b0b9f8171150f343cd`로 병합되었고, `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #55 merge 기록: head `64c6b1ec655db16e808664547e3d9c850f40bc55`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/55#issuecomment-7487386458)는
    PR #54 근거와 AD-028 대기 상태에 실행 가능한 발견 사항이 없다고 확인했습니다. 검증 상태는
    [리뷰 후 코멘트](https://github.com/zxcv859500/Aerodesk/pull/55#issuecomment-7487516639)에
    기록했습니다. PR-triggered run [47856540925](https://github.com/zxcv859500/Aerodesk/actions/runs/47856540925)은
    Linux·Windows가 성공했고 macOS job은 대기 중이었습니다. 같은 head의 push-triggered run
    [47856501046](https://github.com/zxcv859500/Aerodesk/actions/runs/47856501046)은
    Linux·Windows·macOS 모두 성공해 세 플랫폼 검증을 완료했습니다. PR #55는 squash merge commit
    `e8519497667be27f7cf14f6fbb99a97443270609`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #56 merge 기록: head `7424c3a9396511b4bf8841edd4e65b1f456a60df`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/56#issuecomment-7487592154)는
    PR #55 merge 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. 검증 중 PR run
    [47858634829](https://github.com/zxcv859500/Aerodesk/actions/runs/47858634829)의 첫 macOS 시도는
    `scripts/e2e.mjs:341`에서 dialog의 `close` 이벤트가 credential 입력란을 비우기 전에 검사해
    실패했습니다. AD-028에 이미 기록한 race와 일치했으며, [실패·재실행 기록](https://github.com/zxcv859500/Aerodesk/pull/56#issuecomment-7487674229)과
    [최종 결과](https://github.com/zxcv859500/Aerodesk/pull/56#issuecomment-7487934603)를 남겼습니다.
    macOS job 재실행 `146769398578` 및 Linux·Windows job을 포함해 PR run의 세 플랫폼이 모두
    성공했습니다. PR #56은 squash merge commit `1af7e42982153482c30a1a61915ee3513083b6d1`로
    병합되었고 `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #57 merge 기록: head `a56f321e7f520de4749d88c8e2e77a08dee17a1e`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/57#issuecomment-7488045556)는
    PR #56 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. push-triggered run
    [47861572909](https://github.com/zxcv859500/Aerodesk/actions/runs/47861572909)의
    Linux·Windows·macOS job은 모두 성공했습니다. PR-triggered run [47861617027](https://github.com/zxcv859500/Aerodesk/actions/runs/47861617027)은
    병합 확인 시 Windows가 성공했고 Linux·macOS job이 진행 중이었습니다. PR merge checkout과
    branch head의 Git tree SHA가 동일함을 확인했으며 상태를 [PR 코멘트](https://github.com/zxcv859500/Aerodesk/pull/57#issuecomment-7488185263)에
    기록했습니다. PR #57은 squash merge commit `b07d516a8d7082ee9b32ae12aa06d1e056d59fc0`로
    병합되었고 `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #58 merge 기록: head `035184235b6f1b64ebdd536820789267af539d6f`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/58#issuecomment-7488279229)는
    PR #57 리뷰·검증·병합 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered
    Actions run [47863388678](https://github.com/zxcv859500/Aerodesk/actions/runs/47863388678)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #58은 squash merge commit
    `9788b01bed5acb96b694e9a98a93b60bcc4e9b2f`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #59 merge 기록: head `bef70d084db6d2c8c8e467552dd77da041161093`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/59#issuecomment-7488572623)는
    PR #58 검증·병합 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered
    Actions run [47865542169](https://github.com/zxcv859500/Aerodesk/actions/runs/47865542169)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #59는 squash merge commit
    `19acee0caf756381fd19dde896769623e8dbd4e1`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #60 merge 기록: head `2f5ad8b9be3e276444294e7585221fb941116e31`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/60#issuecomment-7488896284)는
    PR #59 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. 검증 상태는 [PR 코멘트](https://github.com/zxcv859500/Aerodesk/pull/60#issuecomment-7489038891)에
    기록했습니다. PR-triggered run [47867880537](https://github.com/zxcv859500/Aerodesk/actions/runs/47867880537)의
    Linux·Windows job은 성공했고 macOS job은 대기 중이었습니다. 앱 소스 변경이 없는 TODO.md
    전용 변경이므로 직전 전체 소스 매트릭스 run `47865542169`의 macOS 결과를 근거로 사용했습니다.
    PR #60은 squash merge commit `08f6e23452f505f307072c0e4835a977f260a1e0`로 병합되었고
    `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #61 merge 기록: head `cb732e4a9d368775b52e4f9cf1c2ad8fce420f7d`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/61#issuecomment-7489111060)는
    PR #60 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. push-triggered run
    [47869540074](https://github.com/zxcv859500/Aerodesk/actions/runs/47869540074)의
    Linux·Windows·macOS job은 모두 성공했습니다. PR-triggered run
    [47869575236](https://github.com/zxcv859500/Aerodesk/actions/runs/47869575236)은 Linux·Windows가
    성공했고 macOS job은 대기 중이었습니다. 검증 상태는 [PR 코멘트](https://github.com/zxcv859500/Aerodesk/pull/61#issuecomment-7489167367)에
    남겼습니다. PR #61은 squash merge commit `792548c426e03f8ea7cd65467fc42845a30cb612`로
    병합되었고 `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #62 merge 기록: head `ff3ca680271026a0c6935801624d3c913b7bec30`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/62#issuecomment-7489242246)는
    PR #61 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered run
    [47870517465](https://github.com/zxcv859500/Aerodesk/actions/runs/47870517465)은 Linux·Windows가
    성공했고 macOS job은 대기 중이었습니다. 앱 소스 변경이 없는 TODO.md 전용 PR이며, 직전 PR #61
    run `47869540074`에서 세 플랫폼 앱 검증이 모두 성공했습니다. 해당 PR-run 상태는 [코멘트](https://github.com/zxcv859500/Aerodesk/pull/62#issuecomment-7489272071)에
    기록했습니다. PR #62는 squash merge commit `ea03fa78ab347aa4b99cf62f848ac382af7c8d80`로
    병합되었고 `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #63 merge 기록: head `3c8fccc9dceabc7996a988afb9dc135ea81b4a8d`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/63#issuecomment-7489351349)는
    PR #62 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered Actions run
    [47871283972](https://github.com/zxcv859500/Aerodesk/actions/runs/47871283972)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #63은 squash merge commit
    `92126d2cc5790d34e836214de6edc635aaba708a`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #64 merge 기록: head `2e0924f4683409275a2b5313882f7ced97cccac7`의 독립 리뷰
    ([첫 리뷰](https://github.com/zxcv859500/Aerodesk/pull/64#issuecomment-7489578737),
    [CI 완료 후 재확인](https://github.com/zxcv859500/Aerodesk/pull/64#issuecomment-7490003617))은
    문서 근거가 정확하고 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered Actions
    run [47872944310](https://github.com/zxcv859500/Aerodesk/actions/runs/47872944310)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #64는 squash merge commit
    `ff4f06c8965e18b5edf4246b2e87547a48994896`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #65 merge 기록: head `3e0e7d69b10498856e4e6df8f34725ce67536304`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/65#issuecomment-7490111389)는
    TODO 기록과 PR #64 근거가 정확하고 실행 가능한 발견 사항이 없다고 확인했습니다.
    PR-triggered Actions run [47876592774](https://github.com/zxcv859500/Aerodesk/actions/runs/47876592774)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #65는 squash merge commit
    `9e833dc972bf4e03540aa505e939e4eb266faf72`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #66 merge 기록: head `3164de861a1cb14fcde8fdba0026ea830b7c3577`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/66#issuecomment-7490421968)는
    TODO 기록과 PR #65 근거가 정확하고 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered
    Actions run [47878681223](https://github.com/zxcv859500/Aerodesk/actions/runs/47878681223)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR #66은 squash merge commit
    `8479333759304930bc21f994b7f01f68cb58b55b`로 병합되었고 `origin/main`에서 같은 SHA를
    확인했습니다.
  - PR #67 merge 기록: head `bcb40edcb675b92e6eff7f027f9a45a6f86d2b87`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/67#issuecomment-7490934293)는
    TODO 근거와 상태에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered run
    [47882790108](https://github.com/zxcv859500/Aerodesk/actions/runs/47882790108)의 Linux·Windows job은
    성공했습니다. 첫 macOS 시도는 queue에서 취소됐고 다음 시도는 `scripts/e2e.mjs:353`에서
    session-link clear race로 실패했으나, macOS job `146869030155` 재실행은 direct WebRTC와 TURN을
    포함해 통과했습니다. [실패·재실행 결과](https://github.com/zxcv859500/Aerodesk/pull/67#issuecomment-7491677901)는
    race 수정을 뜻하지 않으므로 AD-028은 계속 대기 상태입니다. PR #67은 squash merge commit
    `83ce53ac243fd52dd29c0b0c985f39d3064166e7`로 병합되었고 `origin/main`에서 같은 SHA를 확인했습니다.

  - PR #68 merge 기록: head `e1ce2633dfcfd2742ec16d8a53c6335860ba1c64`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/68#issuecomment-7491768675)는 TODO 변경과 PR #67 근거, AD-028 대기 상태에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered run [47888815847](https://github.com/zxcv859500/Aerodesk/actions/runs/47888815847)은 Linux·Windows가 성공했고 macOS 첫 시도는 취소됐습니다. 취소된 macOS 재시도는 병합 시점에 대기 중이었으며, 동일 head의 push run [47888782056](https://github.com/zxcv859500/Aerodesk/actions/runs/47888782056)은 Linux·Windows·macOS 합성 검증 모두 통과했습니다. PR #68은 squash merge commit `cab37e50ff46eb02c77e0e37acd280f4cb208831`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다.
  - PR #69 merge 기록: 최신 head `2d6673f9e465088c79343e4249d18ae696aa73c7`의 [독립 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/69#issuecomment-7492955326)는 완료 상태와 검증 근거에 실행 가능한 발견 사항이 없다고 확인했습니다. PR-triggered run [47896813417](https://github.com/zxcv859500/Aerodesk/actions/runs/47896813417)의 Linux·Windows·macOS job이 모두 성공했습니다. 중복 push run [47896803225](https://github.com/zxcv859500/Aerodesk/actions/runs/47896803225)은 Linux ffmpeg 설치 중 취소했으며 검증 근거로 사용하지 않았습니다. PR #69는 squash merge commit `cbf79481d308e8825f29a5d76acf9ee3d0a34893`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다.
- [ ] **AD-027 · Native PC 디렉터리와 OS 보안 자격 증명 — 진행 중**
  - 선행: 완료한 AD-011의 accountless host-approved device-pairing 범위 결정, native client transport와 서비스 API 구현 계획.
  - 범위: persistent PC/device list, 1회 pairing 승인·취소, OS Keychain/Windows CNG·자격 증명 저장소에
    장치 개인키 저장, 서비스의 공개키 디렉터리와 presence를 구현합니다. browser bearer
    session token을 장기 저장하지 않습니다.
  - 검증: 저장·취소·오래된 pairing 거부의 단위/통합 테스트와 Windows/macOS CI를 추가합니다.
    macOS Keychain adapter 자체는 AD-030, Windows Credential Manager adapter는 AD-031의
    hosted CI에서 검증했습니다. 앱 흐름과 연결된 credential lifecycle 및 두 기기 간
    pairing·취소는 해당 플랫폼에서 별도로 검증합니다.
  - 가상 구현 1단계: Go 서비스에 영속 공개키 디렉터리와 서명 검증 pairing API를 추가합니다.
    192-bit one-time code는 5분 안에 한 번만 쓸 수 있고, client 공개키 소유 증명과 host의
    명시적 서명 승인·취소를 요구합니다. directory 파일에는 공개키, pairing/초대 상태와
    code hash, replay ID·host owner ID, 재시도 가능한 redeem 응답, presence·시각만 저장하고
    private key와 browser session bearer를 받거나 기록하지 않습니다. 단일 relay 프로세스의
    원자적 JSON 저장소이며, v1 파일은 읽을 때 v2 메모리 상태로 올리고 이후 저장에서
    v2로 기록합니다.
    다중 replica 저장소나 native OS 저장소를 대신하지 않습니다.
    상태는 host 1,024개, 전체 invite 4,096개·host별 128개, 전체 pairing 4,096개·host별
    256개, 전체 replay ID 16,384개·host별 1,024개로 제한합니다. 일반 변경은 replay 용량 중
    전체 12,288개·host별 768개까지 사용하고 나머지 4,096개·host별 256개를 취소 요청에
    예약합니다. 따라서 한 host가 초대/replay 용량을 모두 점유해 다른 host의 변경을 막지
    못합니다. 성공한 redeem ID와 복구 응답은 연결된 pair가 보존되는 동안 replay quota에
    계속 포함합니다. 30일 지난 pending/revoked pairing과 180일 동안 pair가 없는 비활성 host를
    정리하며 승인된 pairing은 자동 삭제하지 않습니다. 상한에 도달한 변경은 HTTP 503을
    반환합니다. 이전 버전의 owner 정보 없는 replay ID도 만료 전까지 보존하고, 일반 요청의
    host별 용량 계산에 공용 사용량으로 보수적으로 포함합니다. 이 레거시 ID는 취소 예약
    공간을 차지하지 않습니다. 상태 파일을 교체한 뒤 POSIX 상위 디렉터리도 동기화하고 Windows는
    write-through 파일 교체를 사용합니다.
  - Cloud Linux 가상 검증 (2026-12-08): Docker Go 1.27에서 `go test -race ./...`,
    `go vet ./...`, engine·TURN fixture 빌드가 통과했습니다. 브라우저 단위 16/16,
    디렉터리 race 통합 테스트 20회 반복, direct E2E `host/host` 90프레임과 강제 TURN
    `relay/relay` 91프레임도 통과했습니다. 테스트는 pairing 저장·재시작·승인·취소·코드
    재사용·만료·잘못된 서명·오래된 heartbeat 거부를 확인합니다. 격리된 read-only/nonroot
    컨테이너 smoke test에서 signed host bootstrap·device-list route 및 재시작 뒤 공개키 조회를
    확인했고, Docker volume은
    디렉터리 mode `0700`, 파일 mode `0600`·UID/GID `65532:65532`로 생성됐습니다. Compose
    구문 검사도 통과했습니다. 첫 smoke에서 volume 디렉터리가 `0755`인 결함을 발견해
    Dockerfile의 `COPY --chmod=0700`으로 고친 뒤 재검증했습니다. 상세: [AD-027 가상 검증](docs/validation.md#ad-027-디렉터리-api-가상-검증-2026-12-08).
  - PR #82 첫 리뷰는 만료 재검사, 상태 용량/취소 보장, rename 뒤 디렉터리 동기화 문제를
    발견했고 [수정](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7503779996)했습니다.
    첫 수정 head `36fd73553f4cd5cce35d12e3b79434d763a71fe8`의
    Actions run [47975538643](https://github.com/zxcv859500/Aerodesk/actions/runs/47975538643)은
    Linux·Windows·macOS 모두 통과했습니다. 같은 리뷰어의 2차 재리뷰는 한 host가 다른 host의
    invite/replay quota를 잠식할 수 있고 진행 문서에 최신 run이 빠졌다고 발견했습니다
    ([재리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7504482320)).
  - per-host quota 수정: invite 전체 4,096·host별 128, replay ID 전체 16,384·host별 1,024,
    일반 replay 전체 12,288·host별 768, revoke 예약 전체 4,096·host별 256을 적용했습니다.
    현재 수정 코드에서 Docker Go 1.27 `go test -race ./...`, `go vet ./...`,
    engine·TURN fixture 빌드, directory race 테스트 20회, Windows amd64/macOS arm64 directory
    테스트 교차 컴파일이 통과했습니다. 브라우저 테스트 16/16, direct E2E 92프레임,
    forced-TURN E2E 93프레임, Compose 구문 검사도 통과했습니다.
  - 최신 per-host quota head `912f8cdbbc115cf5451943f25de3cd7ef8576370`의 Actions run
    [47979181716](https://github.com/zxcv859500/Aerodesk/actions/runs/47979181716)은 Linux·Windows·macOS
    job 모두 성공했습니다. 같은 리뷰어의 3차 재리뷰는 이 head에서 승인된 pairing을 초과 보유한
    구버전 상태를 취소할 수 없는 문제와 owner 없는 replay ID의 quota 정책을 추가로 지적했습니다
    ([재리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7504931554)).
    해당 항목은 head `01adb7c4070e8c8194f0b4a1206cc6b9417b72ac`에서 수정했습니다. 새 head의 Actions
    run [47982443646](https://github.com/zxcv859500/Aerodesk/actions/runs/47982443646)은 Linux·Windows·macOS
    job 모두 성공했습니다. 독립 재리뷰는 코드 발견 사항 없이 문서의 대기 상태만 지적했습니다
    ([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505397246)). 문서 head
    `b5f5e73ceb43329c19fc848db137fb850566e94a`의 run [47983427374](https://github.com/zxcv859500/Aerodesk/actions/runs/47983427374)도
    Linux·Windows·macOS 모두 성공했습니다. 재리뷰는 해당 문서 head의 run 기록 누락을 추가로 지적했고
    ([리뷰](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505513823), [최종 상태 보정](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505525008)),
    이 문서 수정에서 기록했습니다. OS 파일 테스트는 macOS Keychain이나 Windows credential store 검증을 뜻하지 않습니다.
  - 레거시 상태 보완 가상 검증 — 구현 head `01adb7c4070e8c8194f0b4a1206cc6b9417b72ac` (2026-12-08):
    초과 승인 pairing을 읽은 뒤 서명된 revoke가
    저장·재시작 후에도 유지되는지, owner 없는 replay ID가 일반 host quota에 공용 사용량으로
    포함되면서 revoke 예약 공간은 보존되는지 회귀 테스트를 추가했습니다. Docker Go 1.27에서
    `go test -race ./...`, `go vet ./...`, directory race 테스트 20회 반복과 Windows amd64 /
    macOS arm64 테스트 바이너리 교차 컴파일이 통과했습니다. Actions run
    [47982443646](https://github.com/zxcv859500/Aerodesk/actions/runs/47982443646)에서도 Linux·Windows·macOS
    job이 성공했습니다. 교차 컴파일은 각 OS 실행 검증이 아닙니다.
  - 문서 증거 보완 — 대상 head `b5f5e73ceb43329c19fc848db137fb850566e94a`: run
    [47983427374](https://github.com/zxcv859500/Aerodesk/actions/runs/47983427374)이 Linux·Windows·macOS에서
    성공했습니다. 이 Actions 결과는 구현 head `01adb7c4070e8c8194f0b4a1206cc6b9417b72ac`의
    [47982443646](https://github.com/zxcv859500/Aerodesk/actions/runs/47982443646)과 구분해 기록합니다.
    리뷰어는 문서 증거 누락 외에 코드 문제를 찾지 않았습니다.
  - PR #82 최종 head `09668740c9ebdbb16961808d79c2ca635c2355f3`의 Actions run
    [47984332226](https://github.com/zxcv859500/Aerodesk/actions/runs/47984332226)은 Linux·Windows·macOS
    모두 통과했습니다. 최종 독립 재리뷰에서 실행 가능한 발견 사항이 없음을 확인했습니다
    ([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/82#issuecomment-7505590077)). PR #82는
    squash merge commit `a5df8c251c8c4751a9dcfbd33af46fa3b8dcb5ab`로 병합됐고 `origin/main`에서 같은 SHA를
    확인했습니다. 이 병합은 AD-027의 서버 디렉터리 단계만 완료하며 전체 AD-027은 계속 미완료입니다.
  - feature PR 범위: 서명 디렉터리 API client, macOS Keychain/Windows Credential Manager identity,
    host 등록·일회 초대, client redeem, 명시적 승인·취소, 로컬 PC 목록·상태 표시를 하나의
    사용자 흐름으로 묶습니다. 이 저장소에는 Windows 앱 UI가 없으므로 Windows 관리 경로는
    `aerodesk-client.exe` CLI로 제공합니다. macOS 호스트에는 SwiftUI 기기 화면을 연결합니다.
    native session signaling/media는 이 등록·관리 feature의 범위 밖입니다.
  - Cloud Linux 가상 검증: Docker Go 1.27.4의 `go test -race -buildvcs=false ./...`,
    `go vet -buildvcs=false ./...`, engine/client/TURN fixture 빌드와 directory client·local store·
    CLI race 테스트 20회 반복이 통과했습니다. Windows amd64/macOS arm64 test binary 교차 컴파일과
    브라우저 단위 16/16도 통과했습니다. 이 로컬 결과는 Windows/macOS 네이티브 실행 검증을
    대체하지 않습니다.
  - 진행: Go API client, 공개 정보만 저장하는 로컬 PC 목록, Windows CLI와 macOS SwiftUI 흐름을
    구현했습니다. Windows CLI는 앞서 검증한 Credential Manager identity를 사용하고, macOS 화면은
    앞서 검증한 Keychain identity를 사용합니다. macOS 앱 창이 열려 있는 동안 화면 선택과 무관하게
    30초마다 host presence와 요청 목록을 갱신하며, Windows host 명령도 presence를 갱신합니다.
    서버 presence는 heartbeat가 90초 넘게 없으면 오프라인으로 바뀝니다. PR #86의 run
    [48008395264](https://github.com/zxcv859500/Aerodesk/actions/runs/48008395264)은 Linux·Windows가
    통과했고 macOS Swift test 컴파일은 명시적 `self` 누락으로 실패했습니다. 이를 고친 run
    [48012226631](https://github.com/zxcv859500/Aerodesk/actions/runs/48012226631)은 Linux·Windows가
    통과했지만 macOS가 `Date.presence` 반환형 오류로 실패했습니다. heartbeat 성공 시 온라인으로 표시하도록
    추가 수정했습니다. 다음 run
    [48012809040](https://github.com/zxcv859500/Aerodesk/actions/runs/48012809040)은 Linux·Windows가
    통과했고, macOS 앱 컴파일도 통과했지만 Swift API 테스트 mock이 streamed request body를 읽지 못하고
    host key test fixture가 최소 길이보다 짧아 실패했습니다. mock이 body stream을 읽도록 하고 fixture key를
    늘렸습니다. 독립 리뷰가 찾은 redeem 복구·앱 전역 heartbeat 문제도 같은 feature에 반영했습니다.
    최종 feature head `427bebf59067a8041e5e922738b5d61c1b27b9af`의 독립 재리뷰에서 실행 가능한
    추가 발견 사항이 없음을 확인했습니다. GitHub Actions run
    [48015764269](https://github.com/zxcv859500/Aerodesk/actions/runs/48015764269)의 Linux·Windows·macOS
    job이 모두 통과했습니다. macOS Swift/Keychain 테스트와 Apple Silicon 앱 빌드, Windows 실행 파일,
    direct/TURN 합성 미디어 검증을 포함합니다.
  - 미완료: 가상 검증과 hosted macOS/Windows CI 결과를 확인한 뒤에도 실제 Mac/Windows 기기 간
    pairing·승인·취소와 외부망 동작은 실제 시험 전까지 미검증입니다. 실제 pairing 결과로 TODO의
    완료 기준을 충족하기 전에는 AD-027 전체를 완료로 표시하지 않습니다.
  - PR #86 병합 근거 (2026-12-08): 최종 head `427bebf59067a8041e5e922738b5d61c1b27b9af`를
    독립 리뷰어가 재검토해 실행 가능한 지적 없음으로 확인했습니다 ([리뷰 로그](https://github.com/zxcv859500/Aerodesk/pull/86#issuecomment-7510412476)).
    Actions run [48015764269](https://github.com/zxcv859500/Aerodesk/actions/runs/48015764269)의 Linux·Windows·macOS가
    모두 성공했습니다. PR은 feature 단위 한 커밋으로 squash merge됐고, GitHub의 Merged 상태와
    `origin/main`에서 merge commit `68a9684a3cb153b3f0360920941c299c930a4af2`를 확인했습니다.
    실제 Mac/Windows 기기 간 pairing과 외부망 검증 전까지 AD-027 전체는 계속 미완료입니다.

- [x] **AD-030 · macOS native client Ed25519 identity의 Keychain 저장 — 완료 (가상 검증)**
  - 선행: AD-027 서버 디렉터리의 client 공개키 등록·서명 계약.
  - 범위: macOS 사용자 Keychain에 client signing seed를 비동기화 항목으로 저장하고,
    안정적인 공개키·`deviceID` 파생, 생성 후 재조회, 명시적 삭제를 제공하는 저장소를 만듭니다.
    room/token이나 다른 bearer 자격 증명은 저장하지 않습니다.
  - 가상 검증: macOS CI에서 isolated service 이름을 사용해 생성·재조회·서명 검증·삭제를
    수행하고 `swift test --package-path macos`를 실행합니다. 저장소 adapter의 테스트는
    물리 장치나 실제 host/client pairing을 요구하지 않습니다. 앱 프로세스 재시작은 이 테스트에
    포함하지 않습니다.
  - 제외: native PC 목록 UI, pairing 승인 화면, 세션 자격 증명·transport 연결, Windows
    credential store, Keychain backup/restore와 하드웨어 격리는 이 작업에서 확인하지 않습니다.
    이들은 AD-027의 남은 범위로 유지합니다.
  - PR #83 head `38ecd179fd353a532fa759c1b6b1714f6547d646`의 macOS 15 runner에서
    Keychain 테스트, Apple Silicon 앱 빌드 및 전체 Actions run [47986676583](https://github.com/zxcv859500/Aerodesk/actions/runs/47986676583)의
    Linux·Windows·macOS job이 통과했습니다. 독립 리뷰는 이 head의 실행 가능한 발견 사항이 없다고
    확인했습니다 ([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/83#issuecomment-7505981365)).
    PR #83은 squash merge `e1bbeaac24cf5fcbde3754859b884363062ad065`로 병합됐고, 병합 뒤 `origin/main`에서
    같은 SHA를 확인했습니다. 앱 프로세스 재시작, 실제 pairing, 다른 OS credential store 동작은
    이 완료 근거에 포함하지 않습니다.

- [x] **AD-031 · Windows native client Ed25519 identity의 Credential Manager 저장 — 완료 (가상 검증)**
  - 선행: AD-027 서버 서명 계약 및 AD-030에서 확정·검증한 32-byte Ed25519 seed, 공개키,
    `deviceID` 형식.
  - 범위: Windows 현재 사용자 Credential Manager의 비-roaming generic credential에 seed를
    저장하고, 동일한 공개키·`deviceID` 파생, 서명, 조회, 삭제를 제공합니다. room/token과
    bearer 자격 증명은 저장하지 않습니다. concurrent first launch에서도 하나의 identity만
    생성되도록 OS mutex로 저장소 작업을 직렬화합니다.
  - 가상 검증: `windows-latest`에서 Credential Manager API를 사용해 생성·재조회·서명·삭제,
    별도 프로세스 재실행 뒤 동일 identity 조회, 동시 첫 실행의 identity 일치를 검사했습니다.
  - PR #84 head `65fde3dbb957172dc8fbf7fd757a9edd0cea89f2`의 Actions run
    [47991111832](https://github.com/zxcv859500/Aerodesk/actions/runs/47991111832)에서 Linux·Windows·macOS
    세 job이 모두 성공했습니다. Windows job은 `go vet ./...`, `go test -race ./...`,
    Credential Manager의 local-machine generic credential 속성, 별도 프로세스 지속성 및
    여섯 프로세스 동시 첫 생성을 실행했습니다. 독립 리뷰는 해당 head에서 실행 가능한 발견
    사항이 없음을 확인했습니다 ([리뷰 코멘트](https://github.com/zxcv859500/Aerodesk/pull/84#issuecomment-7506656597));
    미해결 리뷰 스레드는 없습니다. 로컬 Docker Go 1.27 race/vet와 Windows amd64 테스트
    바이너리 교차 컴파일도 통과했으나, 교차 컴파일은 OS 실행 근거로 세지 않습니다.
  - PR #84는 squash merge commit `92cb1c05941ce718faab1edddb877c26c96a3b31`로 병합됐고
    병합 상태와 같은 SHA의 `origin/main` 포함을 확인했습니다.
  - 제외: Windows UI, PC 목록·pairing 흐름, session transport, macOS·Linux credential store,
    Windows profile 이동·backup 및 두 실기기 간 연결은 이 작업에서 검증하지 않습니다.

- [x] **AD-032 · macOS Keychain client identity의 별도 프로세스 지속성 검증 — 완료 (가상 검증)**
  - 선행: AD-030 Keychain adapter 구현.
  - 범위: 격리된 Keychain service/account에 한 프로세스가 identity를 생성하고 종료한 뒤,
    새 프로세스가 같은 item에서 Ed25519 공개키와 `deviceID`를 다시 파생하는지 hosted macOS
    runner에서 검사합니다. seed나 서명 키 원문은 테스트 출력에 쓰지 않습니다.
  - 완료 기준: 프로세스 간 재조회가 성공하고 첫 실행·재실행의 `deviceID`가 일치하며,
    테스트 item 삭제와 기존 Keychain 테스트·macOS 앱 빌드가 통과합니다.
  - 최종 PR head `b8cfcceedbf233f5bc31890ef345cea4704b64b9`의 Actions run
    [47996458289](https://github.com/zxcv859500/Aerodesk/actions/runs/47996458289)에서 Linux·Windows·macOS
    세 job이 모두 통과했습니다. macOS runner의 Keychain process test, Apple Silicon 앱 빌드와
    합성 direct/TURN 경로도 성공했습니다. PR #85의 첫 리뷰에서 Keychain cleanup 미검증 P2가 나와
    삭제 오류를 실패로 처리하고, 삭제 후 새 프로세스에서 항목 부재를 확인하도록 수정했습니다
    ([리뷰·수정 기록](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507193955)).
    재리뷰에서 진행 상태 문구가 stale하다는 P3를 수정했고
    ([기록](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507323418)),
    최종 리뷰는 해당 head에 실행 가능한 발견 사항이 없다고 확인했습니다
    ([최종 리뷰](https://github.com/zxcv859500/Aerodesk/pull/85#issuecomment-7507392130)).
  - PR #85는 squash merge commit `8dbbb9fd20101672ad27fb4a30cc716a04ec8cd5`로 병합됐습니다.
    GitHub의 Merged 상태와 같은 SHA의 `origin/main` 포함을 확인했습니다.
  - 제외: 앱 UI와 identity store의 앱 연결, 실제 PC pairing/session, Keychain 백업/복구,
    hardware-backed 저장, Mac 실기기 검증은 이 작업에서 다루지 않습니다.

## 선택 항목 — 우선순위·범위 미확정

- [ ] **AD-020 · 텍스트 클립보드 양방향 전달 — 외부 환경 필요**
  - 구현: 제어 채널에서 텍스트를 Mac 클립보드로 보내고, Mac 클립보드 텍스트를
    브라우저로 가져오는 명시적 동작을 추가했습니다. 원격 앱의 Cmd/Ctrl+C·X 후
    호스트 클립보드를 요청하는 흐름도 연결했습니다. 크기는 UTF-8 8 KiB로 제한하고,
    원격 제어 허용 상태와 macOS 손쉬운 사용 권한을 요구합니다.
  - 자동 검증: 브라우저 단위 테스트 11/11, JavaScript 문법 검사, Go 전체 테스트와
    host/protocol/relay race 테스트를 실행했습니다. 2026-12-07 Mac에서 `go test -race ./...`,
    `go vet ./...`, `npm test`, `./scripts/build-macos.sh`, 앱 코드 서명 검증도 통과했습니다.
    `go build -o build/aerodesk-engine ./cmd/aerodesk-engine`과
    `go build -o build/turn-fixture ./scripts/turn-fixture` 뒤
    `npm run test:e2e`와 `E2E_TURN=1 npm run test:e2e`도 각각 합성 영상 61프레임으로
    통과했습니다. E2E는 실제 Mac 화면·권한·클립보드 시험은 아닙니다.
  - Mac 로컬 전달 (2026-12-07): M2 MacBook Air의 로컬 릴레이와 Chrome viewer에서
    호스트 시스템 클립보드와 분리한 브라우저 클립보드 시험 어댑터를 사용했습니다.
    브라우저→Mac과 Mac→브라우저의 양방향 전송, 한글·LF/CRLF 줄바꿈, UTF-8 8,192바이트
    경계값이 모두 바이트 단위로 일치했습니다. 브라우저→Mac 8,193바이트는 거부됐고
    Mac 클립보드는 바뀌지 않았습니다. 시험 전 사용자의 PNG 클립보드는 정확히 복원했습니다.
  - Chrome 실앱 후속시험 (2026-12-07): 실제 Chrome이 `127.0.0.1` 클립보드 읽기 권한을
    요청해 허용했습니다. 시험 뒤 권한은 `요청(기본값)`으로 되돌렸습니다. viewer “원격 Mac에
    붙여넣기”는 ASCII·한글/줄바꿈·8,192바이트에서
    성공 알림을 표시했고 8,193바이트는 길이 제한 알림으로 거부했습니다. “가져오기”는
    요청 알림까지만 확인했으며, 호스트와 viewer가 같은 시스템 pasteboard를 쓰므로 별도
    응답 내용을 대조하지 못했습니다. 사용자 PNG 클립보드는 1개 항목·1개 표현·1,951,960
    바이트가 정확히 복구됐습니다.
  - Mac loopback OS 전달 확인 (2026-12-07): 설치된 Chrome의 headless 모드와 임시
    브라우저 프로필을 사용해 로컬 relay의 실제 viewer, 데이터 채널, macOS pasteboard를
    연결했습니다. 테스트 프로필 안에서만 clipboard read/write 권한을 허용하고 viewer가
    연결된 뒤 호스트 제어를 켰습니다. ASCII·한글/LF·정확히 8,192 UTF-8 바이트가
    브라우저에서 Mac pasteboard로 바이트 단위 일치했고, 8,193바이트는 거부되며 기존
    8 KiB 값이 유지됐습니다. Mac pasteboard에 둔 한글·줄바꿈 문자열도 viewer의
    `navigator.clipboard.readText()`에서 정확히 일치했습니다. 시험 전 pasteboard는 비어
    있었고 종료 후 빈 원본과 정확히 일치하도록 복구했습니다. 임시 Chrome 프로필을 삭제했습니다.
  - Cloud 가상 E2E (2026-12-07): 실제 Go 엔진·로컬 relay·headless Chromium과 메모리 기반
    `navigator.clipboard` adapter를 사용해 direct `host/host`와 강제 TURN `relay/relay` 경로를
    각각 실행했습니다. 양방향 한글·줄바꿈 전송, 양쪽 8 KiB 경계, browser→host 8,193바이트
    사전 거부, host→browser 8,193바이트 내부 pipe 명령 거부와 browser clipboard 미변경, host
    clipboard 요청, 세션 종료 후 clipboard 버튼 비활성화를 확인했습니다. 내부 pipe의 잘못된
    host 명령은 Go 엔진을 오류 종료시키고 브라우저로 전달되지 않았습니다.
    640×360 합성 영상은 direct와 forced-TURN 경로에서 각각 72프레임 디코딩됐습니다.
    이 검증은 macOS pasteboard/TCC, Safari, 실제 클립보드 잔류, 별도 장치 간 동작을 포함하지 않습니다.
  - PR #73 병합 근거 (2026-12-07): 최신 head `2e6eb107d4a12602b70c7514e57adaf7cf7605a7`에서 독립 리뷰어가 처음 발견한 8,193바이트 host→browser 거부 검증 누락을 수정했습니다. [수정 전 리뷰](https://github.com/zxcv859500/Aerodesk/pull/73#issuecomment-7494859414), [수정 후 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/73#issuecomment-7495040807)는 내부 pipe 오류 종료 경로를 확인했고 실행 가능한 추가 발견 사항이 없다고 기록했습니다. GitHub Actions PR run [47910605421, attempt 2](https://github.com/zxcv859500/Aerodesk/actions/runs/47910605421)의 Linux·macOS·Windows job이 모두 통과했습니다. macOS arm64 용량 부족으로 첫 시도는 runner 할당 전에 취소되어 macOS job만 재실행했습니다. 같은 head의 중복 push run [47910590018](https://github.com/zxcv859500/Aerodesk/actions/runs/47910590018)은 quota 절약을 위해 취소했고, PR 검증 결과로 사용하지 않았습니다. PR #73은 squash merge commit `338827dfa8d91f78731f0efd56a96bd2ac688c5d`로 병합됐으며, GitHub의 Merged 상태와 `origin/main`의 commit ancestry에서 확인했습니다.
  - 미완료: Safari 동작, 연결 종료 후 임시 텍스트 잔류 여부, 별도 Windows/macOS 기기 사이의
    전달은 남아 있습니다. 이번 시험은 같은 Mac의 loopback 연결이므로 AD-020은 완료 처리하지
    않습니다.

- [ ] **AD-009 · 443 제한망 지원 — 외부 환경 필요**
  - 구현: TURN/TLS 인증서와 TLS 포트 설정을 지원합니다.
  - Cloud 가상 검증 (2026-12-07): Docker `coturn/coturn:4.19.2-r0`와 임시 인증서로 TLS
    `--network none`으로 외부 인터페이스를 제거한 컨테이너에서 TLS listener, 인증서 이름 검증,
    TURN REST HMAC allocation, RFC 5737 TEST-NET-1 IPv4 peer permission을 확인했습니다.
    시험에서 인증서 경로의 `/`로 설정 생성 `sed`가 실패하는 문제를 찾아 `printf` 기반 생성으로
    수정했습니다. 또한 Coturn 4.19.2의 `denied-peer-ip=::`가 IPv4 peer까지 거부하는 것을
    재현해 해당 규칙을 제거했습니다. 자동 검증은 예약된 TEST-NET-1 주소만 사용합니다.
    기본 5349/TCP 재현 명령은 `scripts/test-turn-tls.sh`입니다.
  - Cloud TCP 443 검증 (2026-12-07): `AERODESK_TEST_TURN_TLS_PORT=443
    ./scripts/test-turn-tls.sh`가 같은 `--network none` 컨테이너 안의 443/TCP listener에서 TLS 인증서,
    TURN REST HMAC allocation, 만료 credential 거부, TEST-NET-1 IPv4 peer permission을 통과했습니다.
    `.github/workflows/ci.yml`의 Linux job에서 기본 5349와 443 실행을 모두 반복하도록 추가했습니다.
    이 검증은 컨테이너 loopback의 포트 설정·인증만 확인하며 공인 서버에 외부에서 접속한 결과가 아닙니다.
  - 병합 근거: PR [#44](https://github.com/zxcv859500/Aerodesk/pull/44)의 최신 head
    `76f26ca8a9707274cfd9568b2f56c974cfe931d3`에서 독립 재리뷰 발견 사항 없음을 확인했습니다.
    GitHub Actions run [47825518878](https://github.com/zxcv859500/Aerodesk/actions/runs/47825518878)의
    Linux·Windows·macOS job이 모두 성공했습니다. PR은 squash merge commit
    `d95f1e898d3a2d27ac5134edfa9b42138929e4bc`로 병합됐고 같은 SHA를 `origin/main`에서 확인했습니다.
  - PR #74 병합 근거 (2026-12-07): 최신 head `ca091a5724654db7c294081cb4b3c89d49ffa291`의 [독립 리뷰](https://github.com/zxcv859500/Aerodesk/pull/74#issuecomment-7496091033)는 Linux CI 443 포트 호출과 격리 경계, TODO 근거에 실행 가능한 지적 없음으로 확인했습니다. PR Actions run [47918254832, attempt 2](https://github.com/zxcv859500/Aerodesk/actions/runs/47918254832)의 Linux·macOS·Windows job이 모두 성공했고, Linux에서 5349·443 TLS 시험을, macOS에서 앱 빌드와 direct/TURN E2E를 통과했습니다. 초기 시도의 Linux·macOS job은 취소됐고, macOS arm64 runner 용량 안내가 기록됐습니다. 두 job을 개별 재실행해 통과시켰습니다. 중복 push run [47918210470](https://github.com/zxcv859500/Aerodesk/actions/runs/47918210470)은 quota 절약을 위해 취소했고 검증으로 사용하지 않았습니다. PR #74는 squash merge commit `4c0b316071804bd9d18b08c854970c1730c88d61`로 병합됐으며 GitHub의 Merged 상태와 `origin/main`의 commit ancestry에서 확인했습니다.
  - Cloud 격리 클라이언트 가상 검증 (2026-12-11): coturn 서버와 클라이언트를 서로 다른
    Docker 컨테이너로 나누고 외부 경로를 차단한 내부 bridge에서 접속했습니다. 기본 5349/TCP와
    443/TCP 모두에서 TLS 체인·호스트 이름 검증, TURN REST HMAC allocation, 만료 자격 증명 거부,
    TEST-NET-1 IPv4 peer permission이 통과했습니다. `bash -n scripts/test-turn-tls.sh`도 통과했습니다.
    근거와 경계는 [검증 기록](docs/validation.md#ad-009-격리된-docker-클라이언트-검증-2026-12-11)에 있습니다.
  - PR [#97](https://github.com/zxcv859500/Aerodesk/pull/97) 병합 기록 (2026-12-11): 최종 head
    `e958a5101b97631dbc6bf0e43afecc3eea681c5a`에서 첫 독립 리뷰의 임시 디렉터리 정리·할당 실패 진단
    지적을 수정했고, 같은 리뷰어의 재리뷰는 추가 발견 사항이 없다고 확인했습니다
    ([1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/97#issuecomment-7606790496),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/97#issuecomment-7606907638)). 기본 5349/TCP와
    443/TCP Docker 시험 및 chmod 실패 주입 정리가 통과했습니다. Actions run `48691410509`,
    `48692823685`, `48693214349`는 쿼터 절약을 위해 취소했으며 검증으로 세지 않았습니다. PR은 squash
    merge commit `32cdfa32a70a1f218a75616cd02c2ab5448b9707`로 병합됐고 GitHub Merged 상태와 `origin/main`에서
    같은 SHA를 확인했습니다.
  - Cloud 가상 TURN/TLS 미디어 검증 (2026-12-11): `npm run test:e2e:coturn-tls`가 coturn 4.19.2를
    host loopback에만 바인딩해 TCP 443 TLS와 UDP relay를 실행했습니다. 임시 self-signed 인증서의
    IP SAN·체인을 검증하고, Go 피어에는 임시 CA bundle을, Chromium에는 해당 인증서의 SPKI만
    허용했습니다. direct UDP 차단 뒤 `turns:127.0.0.1:443?transport=tcp`의 `relay/relay`,
    `relayProtocol=tls`를 확인했고, 합성 1280×720 영상 159프레임과 audio/input, signaling 복구,
    relay 재시작, TURN credential 갱신 회귀가 통과했습니다. Linux CI에도 추가했습니다. 상세 결과는
    [TURN/TLS 합성 미디어 검증](docs/validation.md#ad-009-turntls-합성-미디어-경로-2026-12-11)에 있습니다.
  - PR [#103](https://github.com/zxcv859500/Aerodesk/pull/103) 병합 기록 (2026-12-11): 최종 head
    `89f6ca0dc43fb2166f41d4d65f836de156313e18`에서 1차 리뷰의 미사용 plaintext TCP listener 지적을
    `no-tcp`로 수정하고, coturn TURN/TLS 443 E2E를 다시 통과했습니다. 같은 리뷰어가 재검토해 추가
    실행 가능 발견 사항이 없음을 확인했습니다 ([1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/103#issuecomment-7611557918),
    [재리뷰](https://github.com/zxcv859500/Aerodesk/pull/103#issuecomment-7611661335)). GitHub Actions
    run [48724784284](https://github.com/zxcv859500/Aerodesk/actions/runs/48724784284)의 Linux·Windows·macOS
    job이 모두 성공했습니다. PR은 squash merge commit `f965de9b523c419326dfe76005e50f63b5320b46`로
    병합됐고 GitHub의 Merged 상태와 `origin/main` ancestry에서 같은 SHA를 확인했습니다.
  - 미완료: 가상 시험은 공인 인증서, 외부 TCP 443 접근성, L4 분기, 실제 제한망 방화벽,
    인증서 자동 갱신을 검증하지 않았습니다. 별도 공인 서버/IP 또는 L4 분기와 실제 제한망이 필요합니다.
- [x] **AD-011 · 인증 기능 확장 범위 결정 — 완료 (설계 결정만)**
  - 결정: 브라우저의 공유 링크는 임시 세션 접속 수단으로 유지하고 영구 저장하지 않습니다.
    Native client는 짧은 만료·1회용 pairing code와 host 앱 사용자의 매번 명시적 승인,
    취소 가능한 host/client 기기 키 페어를 필수로 합니다.
  - 초기 범위: 중앙 사용자 계정, 외부 identity provider와 client 간 PC 목록 동기화는 넣지 않습니다.
    PC 목록은 각 client의 OS 사용자 영역에 저장하고, 새 client는 host의 명시적 승인을 받아
    각각 페어링합니다. 표시 이름과 host 플랫폼/capabilities는 각 client에 저장·캐시하고,
    서버 디렉터리는 `hostDeviceID`–`clientDeviceID` 관계, 공개키, pair 상태, presence/lastSeen과
    취소 상태만 보유합니다. 개인키·사용자 계정·room/token은 디렉터리 정보로 저장하지 않습니다.
  - 근거: 계정 공급자나 기기 간 동기화 요구사항은 정해지지 않았지만 native PC 목록의 장기
    자격 증명에는 공유 링크보다 취소 가능한 기기 identity가 필요합니다. 계정을 추가하지 않고
    host 승인과 OS 키 저장으로 v1의 접근 통제를 한정합니다. client 분실 시 host에서 다시 페어링합니다.
  - 제외: RDP 계정 로그인·NLA·MFA·기업형 정책/감사와의 동등성은 범위 밖이며, 무인 접속은
    AD-012에서 별도로 결정합니다. 이 항목은 설계 결정만 완료하며 구현·실기기 검증은 AD-027에 남깁니다.
  - PR #79 병합 근거 (2026-12-08): 최종 head `8e43e901e0d8c6306899a8b3e053ad2601d9388f`의 [3차 독립 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/79#issuecomment-7500313272)는 host 승인과 one-time pairing code의 필수 결합, client 로컬 metadata와 서버 pair directory 경계를 확인해 실행 가능한 발견 사항이 없다고 기록했습니다. 1·2차 발견 사항과 수정은 [1차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/79#issuecomment-7500215196) 및 [2차 리뷰](https://github.com/zxcv859500/Aerodesk/pull/79#issuecomment-7500286624)에 남겼습니다. GitHub Actions PR run [47950772404](https://github.com/zxcv859500/Aerodesk/actions/runs/47950772404)의 Linux·macOS·Windows job이 모두 성공했고, 중복 push run `47950762827`은 취소해 검증으로 사용하지 않았습니다. PR #79는 squash merge commit `5a2ff0d362195ced4cbc0b897c181b4bfae32641`로 병합됐으며 GitHub의 Merged 상태를 확인했습니다.
- [x] **AD-012 · 부가 기능 필요성·우선순위 결정 — 완료 (범위 결정만)**
  - 결정: 기본 제품은 paired native client에서 호스트가 매 세션을 승인하는 화면·입력 흐름입니다.
    영구 무인 접속은 이 보안 모델과 맞지 않아 v1에서 제외합니다.
  - 우선순위: 1) pairing 뒤 실제 세션 요청·승인·signaling 연결(AD-033~AD-035),
    2) 사용자가 명시적으로 실행하는 텍스트 클립보드(브라우저 구현은 AD-020, native 연결은
    AD-034·AD-035), 3) 여러 디스플레이를 동시에 보여 주는 기능(AD-036),
    4) 호스트→클라이언트 시스템 오디오 재생(AD-037).
  - 텍스트 클립보드는 자동 동기화·백그라운드 감시 없이 명시적 사용자 동작만 허용하고,
    AD-020의 UTF-8 8 KiB 제한을 유지합니다. 이미지 클립보드는 v1에서 지원하지 않습니다.
  - 오디오는 호스트 시스템 출력의 단방향 재생만 후보로 둡니다. 원격 마이크·녹음은 v1에서
    제외합니다. AD-037에서 가상 전송·재생 구현은 진행했으며 실기기 검증을 완료 기준에 둡니다.
  - 여러 디스플레이는 별도 P2 작업으로 진행하되, macOS 디스플레이 모드 변경과 동시 무인 접속은
    포함하지 않습니다. AD-001의 실제 화면·배율 확인 전에는 가상 시험만으로 완료 처리하지 않습니다.
  - 파일/드라이브/프린터/USB 장치 리디렉션은 데이터 반출과 권한 표면이 커 v1 범위에서 제외합니다.
    다시 고려할 때는 사용자 요구, 위협 모델, 사용자의 매번 명시적 선택, 파일 크기·경로 제한을
    먼저 별도 결정합니다. 이 결정은 미래 요구사항을 영구 금지하지 않습니다.
  - 의존 순서와 코드 작업: native session 제어 계약(AD-033), macOS native session client(AD-034),
    Windows native session client(AD-035), 다중 화면(AD-036), 오디오 출력(AD-037).
    AD-033~AD-037의 합성 입력·가상 네트워크 검증은 가능하지만 OS 권한·실제 디스플레이·오디오
    장치 검증은 해당 외부 작업에서 별도로 남깁니다.

- [ ] **AD-033 · Pairing 기반 세션 요청·호스트 승인·relay authorization — 진행 중**
  - 선행: AD-027 pairing directory와 AD-030/AD-031 device identity.
  - 범위: 승인된 pairing에서 client 서명 세션 요청, host 승인/거절, 취소·만료·세션 종료를
    처리합니다. 세션은 client·host·pairing ID에 바인딩하고, 한 host는 한 번에 한 viewer만
    허용합니다. relay credential은 짧은 수명의 세션 전용 권한으로 발급하며 상태 파일·로그에
    bearer secret을 남기지 않습니다. 브라우저의 Origin 검사와 기존 일회성 공유 링크는 유지합니다.
  - 상호 인증 계약: [native-client-architecture.md](docs/native-client-architecture.md)의
    session authentication 절차를 그대로 구현합니다. client 서명에는 client ID, pairing ID,
    session ID, fresh nonce와 만료 시각을 묶습니다. host는 승인된 pairing ID와 서버 서명
    authorization을 검증한 뒤 fresh challenge에 host device key로 서명해 possession을 증명합니다.
    승인된 pairing은 세션 요청 자격만 부여하며, host는 매 세션 요청을 별도로 승인해야 합니다.
    서버는 client/host의 fresh nonce와 session ID를 서로 바인딩하고, 해당 pending session의 host
    승인이 끝난 뒤에만 세션·TURN credential을 발급합니다. 서버 서명 authorization은 session ID,
    client/host ID, pairing ID, 양쪽 fresh nonce, 승인 상태와 만료 시각을 함께 보호합니다.
    pairing 취소나 세션 종료는 이미
    발급된 session authorization을 즉시 무효화합니다.
  - 가상 완료 기준: Go 통합 시험에서 host challenge 생략/위조, 다른 pairing·client·host 키,
    서버 authorization 서명 위조와 pairing·client·host·양쪽 nonce·session ID·만료 claim 변조,
    nonce/session 재사용, 만료·취소·종료 뒤 재사용, 승인된 pairing만으로 요청한 세션에는 credential이
    발급되지 않고 해당 pending session을 host가 승인한 뒤에만 발급되는지, revoke 뒤 활성 relay
    teardown, busy 상태와 오류·취소 경로를 확인합니다. macOS CI의 host session-approval UI 시험에서
    키보드만으로 승인·거절하고 이름/역할·상태 변경이 접근성 트리에 노출되며 큰 글자에서도 조작 가능한지
    검사합니다. 이후 합성 peer direct/TURN 연결을 검사합니다.
  - 외부 검증: 실제 Mac host 승인 UI, native OS 입력 해제와 네트워크 전환은 AD-001/AD-002/AD-004에 남깁니다.
  - 가상 검증 (2026-12-08): 세션 전용 persistent signing key, nonce/pair/session 바인딩 API,
    매번 host 서명 승인을 요구하는 audience별 grant, revoke/end/expiry 시 relay 종료와 Swift host 승인 UI를
    구현했습니다. Docker Go 1.27.4의 `go test -race ./...`, `go vet ./...`, Linux build와 Windows amd64·
    macOS arm64 engine 교차 빌드가 통과했습니다. direct·강제 local TURN synthetic WebRTC data-channel
    검증과 grant 만료 peer 종료 시험 5회 반복도 통과했습니다. macOS CI에서 이름/역할·키보드 승인·상태
    알림·busy 상태 동작·큰 글자 UI 테스트를 실행해야 합니다. 최초 PR run `48039033927`은 Swift
    `DirectoryClient.endSession` 누락으로 실패했습니다. 수정 head `c61913c`의 PR run `48040060939`은
    세션 종료 클라이언트 테스트까지 통과했지만 접근성 테스트의 구식 API와 잘못된 NSButton cast로
    실패했습니다. 독립 리뷰의 다섯 지적을 반영한 head `58e0ebe`의 PR run `48046644852`는 Linux job이
    통과했고, macOS는 테스트의 프로토콜 타입·SwiftUI import 오류로, Windows는 elevated runner에서 새
    키 파일의 기본 owner가 사용자 SID와 달라 ACL 검사가 실패했습니다. head `5b0ffe0`의 PR run
    `48049376575`에서 Windows·Linux는 통과했고 macOS Swift 컴파일도 통과했습니다. macOS 시험은 기존
    서명 transcript 기대값 오류, disabled-state 접근성 탐색 및 synthetic key event 미실행으로 실패했습니다.
    이전 재리뷰에서 두 차례 승인 응답 재시도, 종료 클라이언트 서명, 키보드 승인·거절, Windows 사용자
    전용 DACL과 cache 비활성화를 수정했습니다. 최신 재리뷰 head `5a1edce`는 paired host 시작이
    legacy room 값을 보내 항상 거부되는 P1, 앱 재시작 뒤 host grant를 되찾을 방법이 없는 P2, 종료 API
    오류 뒤 재시도할 UI가 없는 P2를 찾았습니다. 이를 수정해 native 시작 시 legacy room을 비우고,
    호스트 서명 `/v1/sessions/active` API가 살아 있는 승인 grant를 반환하도록 했습니다. macOS UI는
    복구된 세션을 다시 시작하거나 종료하고, 종료 실패 시 다시 시도할 수 있습니다. 새 directory API
    시험은 Docker Go 1.27.4 `go test -race ./...`, `go vet ./...`와 Windows amd64·macOS arm64
    교차 빌드에서 통과했습니다. 선행 head `5a1edce`의 run `48050677639`는 macOS Swift UI busy-state
    시험에서 안내 문구를 접근성 트리에서 찾지 못해 실패했습니다. 안내와 비활성화된 버튼을 공유하는
    `SessionApprovalActions`를 직접 시험하도록 UI를 옮겨 수정했습니다. 최신 working tree의 macOS CI와
    독립 재리뷰는 아직 실행 전이므로 AD-033은 완료로 판정하지 않습니다.
    재리뷰 head `bffd1eb`는 busy-state test가 승인/거절 버튼을 optional lookup해 둘 다 접근성 트리에서
    빠져도 통과할 수 있다는 P2를 추가로 찾았습니다. 두 버튼을 필수 unwrap하고 disabled press가 decision을
    호출하지 않는지 검사하도록 수정했습니다. 그 다음 head `91cfb3d`의 CI run `48056254644`에서는
    Swift 컴파일은 통과했으나 macOS UI 시험에서 disabled 버튼이 접근성 트리에 없어 필수 unwrap이
    실패했고, Tab+Space 승인도 실행되지 않았습니다. 버튼을 접근성 트리에 유지하도록 명시하고 test key
    event에 실제 window 번호·key-up을 포함해 수정했습니다. 독립 재리뷰 head `429857c`는 남은 발견 사항
    없음을 확인했고 PR 대화에 기록했습니다. run `48057139655`에서 Linux·Windows는 통과했고 macOS는
    runner 배정 대기 중입니다. PR branch push의 중복 검증을 막도록 workflow push trigger를 `main`으로
    제한했습니다. 독립 리뷰어는 head `5b42ad7`에서 추가 발견 사항이 없다고 확인했지만,
    PR run `48058159762`의 Linux·Windows job은 성공했고 macOS UI 시험 두 건은 실패했습니다. SwiftUI가 disabled approve/deny
    버튼을 접근성 트리에서 제거했고 CI의 합성 Tab+Space 이벤트가 버튼을 활성화하지 못했습니다.
    버튼은 접근성 트리에 두고, busy 상태에서 누르면 원인 메시지를 화면·접근성 초점으로 알리도록
    수정했습니다. 각 대기 요청의 첫 9개 행에는 서로 다른 승인/거절 키보드 단축키를 표시하고
    SwiftUI에 연결했습니다. Docker Go 1.27.4에서 전체 race 테스트·vet 및 Windows amd64/macOS arm64
    engine 교차 빌드는 통과했습니다. Cloud workspace에는 Swift/Xcode가 없어 수정된 macOS UI 시험은
    hosted macOS CI에서 확인해야 합니다. 다음 head `63df822`의 run `48061113385`은 Linux·Windows가
    성공했으나 macOS의 Tab+Space 시험이 계속 실패했습니다. 같은 head 재리뷰에서 busy 버튼을 눌렀을 때
    아무 피드백이 없다는 P2도 확인됐습니다. 각 요청 행별 숫자 단축키와 busy 원인 메시지·접근성 초점을
    추가했고 UI 시험을 이에 맞췄습니다. head `9ee8634`의 run `48063176566`은 Linux·Windows 성공,
    macOS Swift 컴파일 뒤 키보드 승인 테스트에서 SIGSEGV로 끝났습니다. 합성 키 입력을 `NSApp`에서
    창으로 직접 전달하도록 바꿨고, 원인은 단정하지 않았습니다. 같은 리뷰어는 head `4111232`에서
    busy 메시지가 host idle 뒤에도 남는 P2와 두 행의 단축키 실제 라우팅 테스트가 없다는 P3를 찾았습니다.
    busy 상태 변경 때 메시지/접근성 초점을 갱신하고 idle 복구를 검사하며, PairingManagementView의
    두 요청 행에서 서로 다른 shortcut으로 정확한 요청이 승인·거절되는 통합 시험을 추가했습니다.
    head `4111232` run `48064035293`의 Linux·Windows는 통과했고 macOS는 이후 실패했으며, P2/P3 수정은
    그 run에 포함되지 않았습니다. 다음 head `70f23c3`의 run `48066464033`은 Swift 컴파일 뒤 keyboard
    approval test에서 다시 SIGSEGV로 끝났습니다. 테스트는 NSEvent를 `sendEvent`로 보내지 않고
    `NSWindow.performKeyEquivalent`로 바로 전달하도록 바꿨습니다. 바쁜 상태 복구·두 요청 라우팅 테스트와
    이 키 경로를 포함한 새 head CI 및 같은 리뷰어의 재리뷰가 남아 AD-033은 미완료입니다.
    head `123e094` run `48067077729`에서 Linux와 Windows의 race/vet, 직접 WebRTC 및 TURN 경로가
    통과했습니다. macOS Swift 코드는 컴파일됐고 Keychain 4개·DirectoryClient 8개·paired store 3개
    시험도 통과했지만 UI 시험에서 SIGSEGV가 발생했습니다. head `60d9e99`의 재리뷰는 발견 사항 없음으로
    끝났고 Linux·Windows 검증도 통과했으나, run `48069153765`의 macOS `swift test`는 UI 접근성 트리에서
    승인/거절 컨트롤을 찾지 못한 뒤 signal 11로 종료했습니다. 테스트 창을 세션 영역까지 실제 스크롤하고
    활성화하도록 고쳤으며, 실패 시 접근성 ID와 최근 `.ips` crash report를 출력하도록 추가했습니다.
    head `d27502c` run `48071690343`에서는 Linux·Windows race/vet, 빌드와 직접/TURN E2E가 통과했지만,
    macOS 테스트는 `scrollToBottom: Bool` 인자가 같은 이름의 메서드를 가려 컴파일 단계에서 실패했습니다.
    같은 리뷰어의 재검토는 이 P1과 `.ips`의 metadata/report 두 JSON 객체를 한 번에 읽지 못하는 진단기 P2를
    기록했습니다. 인자를 `scrollSessionAreaToBottom`으로 바꾸고 crash report를 연속 JSON decode하도록
    수정했습니다. Head `31978586e5b184b31f25523cca716d0cd12d2f10`은 추가 발견 사항 없음으로 재리뷰됐습니다
    ([PR comment](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7518867137)). Run
    `48072707405`에서 Linux·Windows는 통과했지만 macOS UI 테스트가 SwiftUI 접근성 ID를 찾지 못해
    실패했습니다. 테스트가 window 대신 `NSHostingView`에서 접근성 트리를 시작하고 ignored 접근성
    자식들을 펼치도록 했으며, assertion 실패 때 창을 정리하고 컨트롤을 찾은 뒤 기대값을 만들도록
    수정했습니다. Carson의 head `233de0634f6166e5a70e4d93f7a481eed526fb97` 재리뷰는 복구 세션 및
    두 행 키보드 테스트도 컨트롤 탐색 전에 expectation을 생성한다는 P3를 찾았습니다. 세 테스트 모두
    필수 컨트롤을 찾은 뒤 expectation을 만들도록 수정했으며, run `48074447826`에서 Linux는 통과했고
    macOS는 대기, Windows는 실행 중이어서 새 head 검증으로 대체합니다. 새 hosted CI와 동일 리뷰어의
    재리뷰는 head `968f656e402d9d950e0bff37f7d1ea6e89ea1e39`에서 완료됐고 추가 발견 사항은 없었습니다
    ([PR comment](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7519222811)). 해당 head의
    run `48075432245`는 macOS Swift 컴파일에서 구식 `NSAccessibilityUnignoredChildren` API를 사용해
    실패했으며 UI 시험은 실행되지 않았습니다. SDK 대체 API `NSAccessibility.unignoredChildren(from:)`로
    고쳤습니다. 다음 head `ac4f06857c19e004953bc42ea8e8d7bddac8ec28`의 run `48076214906`에서는
    Linux·Windows 전체 job이 성공했고 macOS Swift 코드는 컴파일됐습니다. Keychain 4개, directory 8개,
    paired store 3개 시험은 통과했지만 첫 SwiftUI 테스트가 빈 접근성 ID 목록으로 승인 컨트롤을 찾지
    못했고 프로세스는 signal 11로 종료됐습니다. crash report는 생성되지 않았습니다. 현재 수정에서는
    NSWindow와 `NSHostingView` 양쪽 AX 트리를 조회하고, 테스트 중 AppKit run loop를 펌프하며,
    AX 노드 수·역할·이름을 실패 진단에 추가합니다. 이 새 수정의 hosted CI와 같은 리뷰어 재검토가
    끝날 때까지 AD-033은 미완료입니다. Head `28db637c211549985103850fca32e47dc26e67f0`의 PR run
    `48077504275`에서는 Linux·Windows 전체 job이 통과했고 macOS Swift 빌드와 Keychain 4개,
    DirectoryClient 8개, paired store 3개 시험도 통과했습니다. 첫 UI 시험에서 승인 컨트롤 ID를
    찾지 못했으며 AX tree는 빈 AXGroup 두 개만 반환했습니다. `.ips` 보고서는 생성되지 않았고
    `swift test`는 signal 11로 종료했습니다. macOS runner 대기 중 취소된 첫 attempt는 검증으로 세지
    않으며, 재실행 attempt의 실패 결과입니다. 후속 수정은 XCTest에서 NSApp activation policy를
    regular로 설정하고 창을 앞으로 표시하며, 기대한 AX identifier가 나타날 때까지 5초 동안
    AppKit 이벤트 루프·레이아웃을 반복 처리하고 창 상태를 실패 진단에 남깁니다. 새 head의 macOS
    CI와 같은 리뷰어 재검토가 끝날 때까지 AD-033은 미완료입니다.
    Head `9d9fc62f9c119d2fa91f1b57fdf9fb787f5ae03c`의 run `48082484049` attempt 1은 macOS runner를
    15분 배정받지 못해 자동 취소됐고 Linux·Windows는 통과했습니다. attempt 2에서 macOS Swift 빌드와
    Core 테스트 15개는 통과했지만 UI 시험은 동일한 빈 AX tree와 signal 11로 실패했습니다. 진단에서
    `NSWindow.isVisible == true`, `isKeyWindow == false`, `NSApp.isActive == false`, activation policy
    `regular`가 확인됐습니다. XCTest 시작 시 `NSApp.finishLaunching()`을 호출하고 activation 뒤 창을
    key/main으로 설정하는 수정과 새 hosted 검증·재리뷰가 남아 AD-033은 미완료입니다.

    Head `067d3c2053016d25a9a075170d8f47f9e0a1f71a`의 run `48086899342`도 macOS runner를
    15분 배정받지 못해 자동 취소됐습니다. Linux·Windows job은 통과했습니다. 후속 head
    `630adf4`의 run `48093646482`에서는 macos-14 label이 지원되지 않아 macOS job이 즉시 취소됐습니다.
    공식 runner label `macos-15`로 복구했으며 새 hosted 검증과 같은 리뷰어 재검토가 남았습니다.

    Head `d29be6f`의 run `48094226647`은 macOS 15.8.2 arm64에서 Swift 컴파일과 Core 테스트 15개가
    통과했지만 첫 접근성 UI 시험에서 앱이 비활성 상태이고 빈 AXGroup만 보여 실패했습니다. Linux·Windows는
    통과했습니다. `.ips` crash report는 없었습니다. XCTest 안에서 `NSApplication.run()`을 잠시 실행해
    AppKit 활성화 이벤트를 처리하고, 실패 진단에 `isRunning`도 추가했습니다. 새 CI·재리뷰가 남아 있습니다.
    Head `862c9b2`의 run `48096568347`에서 활성화는 해결되어 `NSApp.isActive`와 창 key 상태가 모두 true였지만,
    접근성 트리에는 여전히 빈 AXGroup만 있었고 signal 11로 끝났습니다. Linux·Windows는 통과했습니다.
    XCTest의 `NSHostingView` 대신 실제 창의 `NSHostingController`를 통해 SwiftUI root를 host하도록 바꿨습니다.
    새 macOS CI와 같은 리뷰어 재검토가 남았습니다.
    Head `b1ed742`의 run `48097687856`에서도 Linux·Windows와 macOS Core 15개는 통과했습니다. UI 시험은
    controller view 높이가 0인 것을 진단했고 접근성 요소를 찾지 못해 signal 11로 끝났습니다. 테스트 창의
    원래 콘텐츠 크기를 controller의 preferred size와 hosted view frame에 명시하고 자동 size 변경을 끕니다.
    새 macOS CI와 같은 리뷰어 재검토가 남았습니다.

    Head `c2553c2`의 run `48098789231`에서 Linux·Windows는 통과했습니다. macOS Swift 빌드는 끝났으나
    XCTest가 결과를 내지 않고 6분 이상 진행되어 run을 취소했고, 정리 단계에서 `xctest`가 종료됐습니다.
    새 controller와 함께 사용한 `NSApplication.run()` 호출을 제거하고 Swift test step에 3분 제한을 둡니다.
    새 hosted 검증과 같은 리뷰어 재검토가 남았습니다.
    Head `275e444`의 run `48100880117`에서는 macOS Core 15개가 통과했지만 XCTest 창은 900×700이어도
    앱 비활성·비 key 상태였고 SwiftUI AX tree가 비어 UI 시험이 실패했습니다. Windows는 통과했고 Linux job은
    새 head로 대체될 당시 진행 중이라 결과로 세지 않습니다. GitHub runner에서 앱이 비활성이면 UI 테스트가
    안전하게 skip되지 않아 signal 11로 종료했습니다. 따라서 hosted CI에서는 Core 테스트만 선택 실행하고,
    재시도·세션 모델 시험을 Core target으로 이동했습니다. 접근성·키보드 UI 확인은 로그인된 Mac 세션에
    남겨 AD-033은 미완료로 둡니다.
    Head `bcc6627`의 run `48102806127`에서는 Linux·Windows와 macOS Core 테스트 15개가 통과했지만,
    첫 SwiftUI UI test가 다시 signal 11로 실패했습니다. `swift test`가 Core target만 실행하도록 필터링하고
    UI test target은 로그인된 Mac의 별도 검증용으로 남겼습니다. 가상 Core 테스트는 16개로 실행합니다.
    Head `0684d55`의 run `48104315511`은 macos-15 ARM capacity 제한으로 macOS job이 대기 상태였습니다.
    공식 `macos-15-intel` runner로 변경하고 앱의 arm64 cross-build는 유지합니다.
    Head `3bb2aaf5febfa2e62ec3bfdc68c21b7649a60e01`의 run `48105067444`에서는 Linux·Windows·macOS job이
    모두 성공했습니다. macOS Core 테스트 16개와 Apple Silicon 앱 cross-build, 합성 direct/TURN 시험이
    통과했지만, headless runner에서는 SwiftUI 접근성·키보드 UI target을 실행하지 않았습니다. Carson의
    재리뷰는 기존 테스트가 실제 창에 붙지 않은 별도 `NSHostingView`의 접근성 트리도 함께 조회해,
    실제 창 UI가 아니라 중복 테스트 뷰만으로 assertion을 통과할 수 있다는 P2를 찾았습니다.
    테스트가 동일한 `NSHostingView`를 창의 `contentView`로 사용하고 `hostingView.window` 연결을 단언하도록
    고쳤습니다. 이 수정 head의 Actions run [48107366510](https://github.com/zxcv859500/Aerodesk/actions/runs/48107366510)은
    Linux·Windows·macOS job 모두 성공했습니다. Swift contract 16개, Apple Silicon arm64 앱 빌드,
    direct/TURN 합성 E2E가 통과했고 UI XCTest target도 컴파일됐습니다. headless macOS runner에서는
    접근성·키보드 UI 시험 자체를 실행하지 않았습니다. Carson의 정확한 head 재리뷰는 P2 해결과 남은
    실행 가능한 발견 사항 없음을 확인했습니다 ([PR 기록](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7523970080)).
    이 검증·리뷰 근거를 포함한 최종 head `02679ee71817deb52ae37fa2bd937dad20fe4d9e`의 Actions run
    [48109961053](https://github.com/zxcv859500/Aerodesk/actions/runs/48109961053)도 Linux·Windows·macOS
    모두 통과했습니다. macOS Core 16개, Apple Silicon arm64 앱 빌드, direct/TURN 합성 E2E가 성공했고,
    headless runner에서 SwiftUI 접근성·키보드 UI 시험을 실행하지 않은 제한은 그대로입니다. Carson의
    해당 문서 head 재리뷰는 발견 사항 없음을 확인했습니다
    ([PR 기록](https://github.com/zxcv859500/Aerodesk/pull/88#issuecomment-7524087256)).
    PR [#88](https://github.com/zxcv859500/Aerodesk/pull/88)은 squash merge commit
    `198a509a3336a4a0916533cc17d268e0f68304fb`로 병합됐으며, GitHub Merged 상태와 `origin/main`에서
    같은 SHA를 확인했습니다. 로그인된 Mac UI 시험은
    `swift test --package-path macos --filter AeroDeskUITests.SessionApprovalAccessibilityTests`로 남아 있고,
    실제 Mac 권한·입력, 장치 간 pairing과 외부망 검증도 미완료이므로 AD-033은 완료 처리하지 않습니다.
    2026-12-10 headless 후속 작업: 새 `AeroDeskViewContractTests` target에 고정한 ViewInspector 의존성을
    사용해 AppKit 창 없이 승인/거절 접근성 이름·힌트·식별자, host busy 안내, 승인·거절 동작 연결을 검사합니다.
    macOS CI에서 이 target을 실행하도록 했습니다. 최초 Actions run [#48595064927](https://github.com/zxcv859500/Aerodesk/actions/runs/48595064927)은
    Swift 테스트 전에 Package.swift의 `products`·`dependencies` 선언 순서가 잘못되어 실패했습니다. 이를
    바로잡았습니다. 독립 리뷰는 busy 버튼 시험이 비동기 요청을 충분히 기다리지 않는 P2를 찾아 inverted
    expectation으로 1초 동안 요청이 발생하지 않는지 기다리도록 수정했습니다. 같은 리뷰어 재리뷰에서는 거절 시험도
    요청 완료 전에 끝날 수 있다는 P2가 나와 거절 상태 반영·요청 제거를 기다리고 host 시작 콜백의 inverted
    expectation을 확인하도록 수정했습니다. 후속 Actions run [#48596807119](https://github.com/zxcv859500/Aerodesk/actions/runs/48596807119)에서는
    macOS app/test target build와 Core 21개가 통과했지만 새 contract test 4개는 ViewInspector 0.9.11이 현재 SwiftUI
    `ButtonAction`을 호출하지 못하고, SwiftUI가 `accessibilityHidden(false)` modifier를 생략해 실패했습니다.
    ViewInspector 0.10.5는 현재 SwiftUI 버튼 동작을 호출하지만, 최신 head `64ca2c6`의
    macOS 15 SDK 빌드에서 라이브러리가 SDK에 없는 `GlassEffectTransition`을 참조해 실패했습니다
    (workflow_dispatch run [#48601835577](https://github.com/zxcv859500/Aerodesk/actions/runs/48601835577)).
    Swift 6의 `Button.tap()` 문제를 수정한 upstream 0.10.2 release commit
    `a6fcac8485bc8f57b2d2b55bb6d97138e8659e4b`로 pin을 낮췄습니다. 이 revision에는 macOS 26 전용
    `GlassEffectContainer.swift`가 없습니다. ViewInspector 0.9.11에서 발견된 버튼 호환 문제 회귀를
    새 macOS CI에서 확인해야 합니다. Run [#48599026835](https://github.com/zxcv859500/Aerodesk/actions/runs/48599026835)은
    `brew install ffmpeg`가 9분 넘게 끝나지 않아 취소했습니다. Homebrew 자동 갱신을 끄고 10분 제한을 둔
    뒤에도 run [#48604016232](https://github.com/zxcv859500/Aerodesk/actions/runs/48604016232)은 FFmpeg 설치에
    7분 이상 머물러 취소했습니다. macOS job에서 중복 Playwright/FFmpeg direct·TURN E2E를 제거하고,
    해당 합성 경로는 계속 실행하는 Linux·Windows job에 맡겼습니다. macOS lane은 Swift 앱·계약 시험,
    Go/web 단위 검사, arm64 앱·DMG 패키징과 Go 빌드를 유지합니다. 거절 시험은 응답 완료 상태와 host
    콜백 부재까지 확인합니다. 최종 head `e99c5a62b368d2ec9417131739c38ab8a58a2ce2`의 Actions run
    [#48606949306](https://github.com/zxcv859500/Aerodesk/actions/runs/48606949306)은 Linux·macOS·Windows
    세 job이 모두 성공했습니다. macOS에서는 Swift 앱/test target build, Core 21개와 headless contract 4개,
    Apple Silicon 앱·DMG lifecycle 및 Go 빌드를 통과했습니다. Linux와 Windows는 synthetic direct/TURN E2E를
    통과했고, Windows에서는 UI Automation과 설치 수명주기도 성공했습니다. 독립 7차 재리뷰는 실행 가능한
    발견 사항 없음을 확인했습니다 ([PR 코멘트](https://github.com/zxcv859500/Aerodesk/pull/95#issuecomment-7594974176)).
    PR [#95](https://github.com/zxcv859500/Aerodesk/pull/95)은 squash merge commit
    `2a137c8e2c6c36f337f9a24b31d631cdf093718c`로 병합됐고 GitHub merged 상태와 `origin/main`에서 같은 SHA를
    확인했습니다. 이 PR은 headless SwiftUI 값 계약을 검증합니다. OS 접근성 트리, 실제 키 이벤트 전달,
    큰 글자 레이아웃과 VoiceOver는 확인하지 않았습니다. AD-033은 미완료로 유지하고 가능한 가상 검증을 계속합니다.
    실기기 UI 확인은 계획하지 않습니다.
    2026-12-11 가상 후속 시험: `SessionApprovalContractTests`에서 화면 값을 `.accessibility5`로 설정한 뒤
    승인·거절 버튼의 접근성 이름·힌트를 확인하고 승인 버튼 탭 시 주입한 결정 핸들러가 승인 결과를 반환해
    host에 grant가 전달되는지 검사하도록 추가했습니다. workflow_dispatch run
    [#48702577299](https://github.com/zxcv859500/Aerodesk/actions/runs/48702577299)의 Linux·Windows·macOS 및
    checksum 검증 job이 모두 성공했고, macOS에서 기존 Swift 계약 테스트와 새 Accessibility 5 계약 테스트,
    Apple Silicon 앱/DMG lifecycle이 통과했습니다. 이 시험은 ViewInspector 값 계약만 확인하며 실제 큰 글자
    레이아웃, OS 접근성 트리, 키 이벤트·VoiceOver는 검증하지 않습니다. 정확한 코드 head는
    `839048a5a313b768f53e60f67f8e272db6efd14b`입니다. PR [#100](https://github.com/zxcv859500/Aerodesk/pull/100)의
    독립 1차 리뷰는 실제 DirectoryClient 호출로 오해될 수 있는 문구(P3)를 찾아 injected decision handler로
    정확히 고쳤고 ([기록](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608548240)), 2차 리뷰는
    test name이 승인·거절 모두를 조작한다고 오해될 수 있다고 지적해 승인 동작만 실행하는 이름으로 바꿨습니다
    ([기록](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608661205)). 3차 리뷰는 남은 실행 가능
    발견 사항이 없음을 확인했습니다 ([기록](https://github.com/zxcv859500/Aerodesk/pull/100#issuecomment-7608709254)).
    최종 head `ae1a605dd758c1cdc6e46dabf367c9225fab94a4`의 Actions PR run
    [#48705491406](https://github.com/zxcv859500/Aerodesk/actions/runs/48705491406)에서 Linux·Windows·macOS가
    모두 통과했습니다. PR은 squash merge commit `0cf4a337e03d1804327944a1298ad507b8532dcd`로 병합됐고,
    GitHub merged 상태와 `origin/main`의 같은 SHA를 확인했으며 feature branch를 삭제했습니다. AD-033은 실제
    OS 접근성 트리·키 입력·VoiceOver·권한 동작 검증이 남아 있어 미완료로 유지합니다.

- [ ] **AD-034 · macOS native paired-session client — 가상 구현 병합, UI/OS 동작 미검증**
  - 선행: AD-033.
  - 범위: Keychain identity로 paired host를 선택해 세션을 요청하고 승인 대기/취소/종료 상태를
    표시하며, 합의된 native transport에서 영상을 표시하고 입력·텍스트 클립보드를 연결합니다.
  - 구현: **원격 연결** 화면, Keychain 기반 pair 선택·세션 요청/승인 대기/취소/종료, server-signed
    viewer grant 검증, native Go viewer sidecar, H.264 RTP reassembly와 CoreMedia renderer,
    pointer/wheel/supported-key control, focus-loss `release`, 명시적 양방향 text transfer를 연결했습니다.
    Viewer가 먼저 relay에 도착해도 host 합류 알림을 기다린 뒤 offer를 보내도록 relay 계약을 확장했습니다.
  - Cloud Linux/Docker 가상 검증: `go test -count=1 ./...`, `go test -race -count=1 ./...`,
    `go vet ./...`, `GOOS=windows GOARCH=amd64 go build -buildvcs=false ./...` 통과.
    viewer sidecar가 loopback approved session에서 합성 H.264 IDR과 `clipboard-set` control을
    주고받는 통합 시험, H.264 single-NAL/STAP-A/FU-A·Annex-B와 8 KiB 경계 단위 시험,
    relay direct/TURN E2E도 통과했습니다. Windows 교차 빌드는 Go 공통 엔진만 확인합니다.
    2026-12-08 추가 코드 점검에서는 PeerConnection 연결 알림이 control DataChannel 준비보다
    먼저 도착할 수 있어 입력 버튼이 너무 일찍 활성화될 경로를 제거했습니다. DataChannel의
    실제 open 이벤트만 viewer 입력 준비 상태로 보고, 수정 뒤 Go 전체·race 테스트, vet,
    Windows amd64 교차 빌드와 `git diff --check`를 다시 통과했습니다.
    독립 리뷰 P2에서 sidecar가 자체 취소 직후 context 상태를 검사해 relay 접속 및 입력
    오류를 정상 종료로 삼키는 경로를 찾았습니다. 부모의 명시적 취소·pipe EOF만 정상으로
    처리하도록 고치고 relay 오류·잘못된 입력·부모 취소 회귀를 10회 race 테스트했습니다.
    추가 독립 리뷰의 P2도 반영했습니다: main actor 프레임 callback의 중복 Task를 제거하고,
    RTP sequence gap/timestamp 경계에서 손상 access unit을 버리며, RTP duration 곱셈을
    64-bit로 넓혔습니다. 좌·우·기타 마우스 drag 이벤트를 전달하고, 서버가 요청을 만들고
    응답만 잃은 경우 session ID를 보존해 조회·취소하며, 세션이 없으면 UI가 재요청 상태로
    복구하도록 했습니다. sequence gap·timestamp reset·sequence wrap·50ms duration과 오류/
    취소 회귀를 추가했습니다. Docker Go 전체·race 테스트, vet, Windows amd64 교차 빌드와
    `git diff --check`가 통과했습니다. Swift/CoreMedia/macOS UI 시험은 여전히 Mac에서 실행해야 합니다.
    후속 독립 리뷰에서는 pairing 응답이 저장된 host ID나 공개키와 다를 때 세션 challenge를
    만들기 전에 거부해야 한다는 P2를 발견했습니다. 선택한 `PairedHost`의 ID·공개키를 요청
    경계까지 전달해 비교하고, 둘 중 하나라도 바뀐 pairing은 `/sessions/challenge`에 도달하지
    않는 Core 테스트를 추가했습니다. 추가 리뷰에서 지적된 malformed input 시험이 relay 접속
    실패를 잘못 통과로 볼 수 있던 점도 고쳤습니다. 이제 loopback WebSocket relay가 `ready`를
    응답한 뒤 잘못된 입력을 보내고 정확한 `invalid control event` 오류를 확인합니다. 두 수정 뒤
    Docker Go 전체·race 테스트, vet, Windows amd64 교차 빌드와 `git diff --check`가 통과했습니다.
  - Hosted macOS 가상 검증: Actions run [48452775110](https://github.com/zxcv859500/Aerodesk/actions/runs/48452775110)
    (head `ece24cd4142f92a56e2bae6d4b3be7057ee286a4`)에서 macOS SDK·앱 코드가 컴파일되고
    Core 계약 테스트 20개가 통과했습니다. `ViewerSessionAccessibilityTests`는 hosted runner의
    접근성 트리에서 버튼을 찾지 못해 실패 후 signal 11로 끝났고, `SessionApprovalAccessibilityTests`는
    실행되지 않았습니다. 이 runner는 interactive WindowServer를 제공하지 않으므로 workflow는 UI test
    target을 빌드해 컴파일만 확인하고 Core 계약 테스트만 실행하도록 변경했습니다. 최신 head의
    결과는 PR #89 Actions check로 추적합니다. UI 접근성·키보드 흐름을 통과한 것으로 간주하지 않습니다.
    최종 head `487d0b291e714c6e1c109c7cf75007a0456e3e12`의 run
    [48454090507](https://github.com/zxcv859500/Aerodesk/actions/runs/48454090507)은 Linux·Windows·macOS
    세 job 모두 성공했습니다. macOS test target 빌드, Core 20개, Apple Silicon 앱 빌드와 합성 direct/TURN
    검사도 통과했습니다. PR [#89](https://github.com/zxcv859500/Aerodesk/pull/89)은 squash merge
    commit `4d8835d9fca6017c266474fd851af805ccbdf06d`로 병합됐고, 해당 SHA를 `origin/main`에서 확인했습니다.
  - 실제 화면 표시·키보드/포인터 주입, OS pasteboard 권한, VoiceOver 사용감과 장치 간 pairing/외부망은
    검증되지 않은 상태입니다. 해당 동작을 확인하기 전에는 AD-034를 완료 처리하지 않습니다.

- [ ] **AD-035 · Windows native paired-session client — 가상 검증 완료, 플랫폼 검증 미완료**
  - 선행: AD-033.
  - 범위: Credential Manager identity를 사용해 paired host를 선택하고 세션 요청·상태·취소를
    처리하는 Windows client UI를 제공합니다. 현재 관리 CLI는 유지합니다.
  - 구현 방향: WPF native shell과 WebView2 H.264/WebRTC viewer를 추가합니다. 기존 Go client가
    Credential Manager identity, signed directory session 요청·상태·취소와 grant 검증을 맡고,
    구조화된 표준 입출력 경계로 WPF에 결과를 전달합니다. Viewer grant는 메모리에서만 WebView2에
    전달하며, relay는 전용 `.invalid` origin을 viewer 역할에만 허용합니다. 로컬 클립보드는 WPF의
    명시적 사용자 동작으로 제한합니다.
  - 구현 현황: `devices --json` 및 session request/status/cancel CLI를 추가했습니다. 저장된 host ID와
    공개키를 세션 생성 전 비교하며, final request 응답 유실 시 challenge ID를 반환해 중복 요청 없이
    조회·취소합니다. WPF는 paired PC 선택, 세션 상태/취소, 명시적 입력 활성화, 텍스트 전송·요청·복사를
    제공하고 WebView2 viewer 자산은 앱 패키지에 포함합니다.
  - 가상 완료 기준: Windows CI에서 앱 빌드와 API/signaling·세션 상태 테스트를 수행하고,
    합성 H.264 decode path와 입력/텍스트 clipboard protocol 계약을 검증합니다. UI 접근성 트리의
    이름/역할·상태 알림, 키보드만으로의 주요 흐름 이동·실행과 큰 글자 레이아웃을 자동 검사합니다.
    Narrator 실제 사용감은 별도 플랫폼 검증으로 남깁니다.
  - 로컬 가상 검증: Docker Go 1.27.4의 `go vet ./...`, `go test -race ./...`, Windows amd64 Go client
    build가 통과했습니다. Web input/viewer protocol test 21개와 합성 H.264 direct(100 frames)/TURN
    (97 frames) E2E가 통과했습니다. JSON escaping 뒤에도 8 KiB clipboard 계약을 유지하도록 control 메시지
    상한을 64 KiB로 맞췄고, viewer의 초기 연결·ICE 대기 timeout·재연결 bounded retry, backpressure·최대 clipboard payload 단위 검사를
    추가했습니다. .NET 10.0.405의 Windows-target WPF/UI project build와 win-x64
    publish에서 Go helper 및 WebView2 자산을 확인했습니다. UI 자동화가 WebView2를 실제 초기화하고
    로컬 viewer의 준비 메시지까지 기다리도록 보강했습니다. 상세 근거는 `docs/validation.md`와
    `docs/native-client-architecture.md`에 있습니다.
  - 가상 검증 완료 (2026-12-10): GitHub Actions run
    [48497054239](https://github.com/zxcv859500/Aerodesk/actions/runs/48497054239), head
    `5fb9ccd077ecc3cb21f1874d662d189014a2680a`의 Linux·Windows·macOS job이 모두 성공했습니다.
    Windows runner에서 `go vet ./...`, `go test -race ./...`, WPF/UI-check build, WebView2 Runtime,
    UI Automation(접근성·키보드·clipboard·pending request 취소/재시도), win-x64 package publish와
    합성 H.264 direct/TURN E2E를 통과했습니다. Linux·macOS Go/web 및 합성 direct/TURN 검사도 통과했고,
    macOS Swift identity 검사와 Apple Silicon 앱 빌드도 통과했습니다. 상세 근거는
    `docs/validation.md`와 `docs/native-client-architecture.md`에 있습니다. relay viewer가 host보다
    먼저 연결·offer하는 경로의 nil-host 종료도 수정하고 race 회귀 시험을 추가했습니다.
  - 최신 문서 head `e18e6d840437937e149047d886ea5d4e8b048064`의 Actions run
    [48498933884](https://github.com/zxcv859500/Aerodesk/actions/runs/48498933884)에서도 Linux·Windows·macOS
    세 job이 모두 성공했습니다. PR [#90](https://github.com/zxcv859500/Aerodesk/pull/90)은 독립 리뷰에서
    실행 가능한 발견 사항이 없음을 확인한 뒤 squash merge commit
    `32c703e351312f22abb4fcf256e9597dcff1e5ac`로 병합했고, 같은 SHA를 `origin/main`에서 확인했습니다.
  - 플랫폼 검증 미실시: 실제 Windows 입력, OS clipboard, Narrator, 실제 기기 간 pairing·외부망 연결은
    확인하지 않았으므로 작업 전체를 완료로 표시하지 않습니다. 실기기 검증을 진행하지 않는 계획에 따라
    이 조건들은 미검증으로 남기며, 가상으로 완료 가능한 후속 작업은 진행합니다.

- [ ] **AD-036 · 다중 디스플레이 세션 지원**
  - 구현 선행: AD-034와 AD-035. AD-001은 실제 디스플레이/배율 검증 선행 조건이며,
    합성 화면을 사용한 가상 구현·검증은 실제 장비 시험을 기다리지 않고 진행할 수 있습니다.
  - 범위: 사용자가 승인한 화면만 세션에 포함하고 화면별 크기·배율·포인터 좌표를 분리합니다.
    macOS 디스플레이 모드는 변경하지 않습니다.
  - 가상 완료 기준: 최대 4개 video slot을 미리 협상하고 두 개 이상의 합성 track을 direct/TURN으로
    전송·디코딩합니다. 화면 선택·추가·제거는 기존 PeerConnection을 재사용하고, 화면별 resize·입력·
    RTP 프레임 상관관계와 좌표 경계를 확인합니다.
  - 가상 검증 (2026-12-10): `go vet ./...`, `go test -race ./...`, `npm --prefix web test`,
    `npm run test:e2e`, `E2E_TURN=1 npm run test:e2e` 통과. direct는 host 후보, TURN은 relay 후보로
    확인했습니다. 두 화면 동시 디코딩, metadata에 따른 추가·제거와 사전 협상 slot 재사용,
    화면별 입력·해상도·프레임 상관관계, native viewer sidecar의 screen-tagged frame 전달을
    합성 검증했습니다. Windows WebView JavaScript는 fake DOM/data channel 단위 시험으로 화면
    metadata·입력·해상도 전달을 확인했습니다.
  - 미검증: macOS ScreenCaptureKit에서 여러 실제 디스플레이 캡처, 실제 Retina 배율·화면 분리/재연결,
    권한 변화 중 복구 및 OS 입력 효과는 확인하지 않았습니다. 실제 외장/Retina 화면은 AD-001에 남깁니다.
    이 때문에 전체 작업은 완료 표시하지 않습니다.
  - PR [#91](https://github.com/zxcv859500/Aerodesk/pull/91)은 head
    `29ed8e482cc7254b09249bc93b873f677365ffc1`에서 독립 리뷰 재검토를 마쳤고,
    [리뷰 코멘트](https://github.com/zxcv859500/Aerodesk/pull/91#issuecomment-7582126421)는 남은 실행 가능한
    발견 사항이 없다고 기록했습니다. Actions [run 500](https://github.com/zxcv859500/Aerodesk/actions/runs/48519198510)의
    Linux·macOS·Windows job이 모두 통과한 뒤 merge commit
    `fe4c12bd4a5282d21a4e50f1950d5d8a89ef2974`로 병합됐고, 같은 SHA를 `origin/main`에서 확인했습니다.
    이 근거는 가상 검증 범위만 충족합니다. 실디스플레이·Retina·hotplug·권한·실제 OS 입력 검증은 하지 않아
    작업을 미완료로 유지합니다. 세부 검증은 `docs/validation.md`에 기록했습니다.

- [ ] **AD-037 · 호스트 시스템 오디오 재생**
  - 선행: AD-033~AD-035.
  - 범위: 호스트 시스템 출력 오디오를 viewer로 전송하는 단방향 재생만 지원합니다.
    원격 마이크/녹음 및 OS 전체 오디오 장치 리디렉션은 제외합니다.
  - 가상 완료 기준: 결정한 오디오 포맷·전송·mute·세션 종료 계약을 합성 PCM으로 시험하고,
    패킷 손실·재연결·영상과의 동기화 동작을 가상 경로에서 검사합니다. 실제 오디오 장치·지연은
    별도 Mac/Windows 검증으로 남깁니다.
  - 구현 계약: 48 kHz stereo s16le PCM 20 ms frame을 Opus 128 kbit/s RTP로 전송하며
    host opt-in과 host mute 상태를 전달합니다. host mute 시 silence frame으로 RTP clock을
    유지하고, viewer는 사용자 동작 전까지 로컬 mute합니다. 브라우저/Windows WebView는 primary
    video와 같은 WebRTC stream에서 재생하며 native macOS viewer는 Opus PLC와 AVAudioEngine을 사용합니다.
  - 가상 검증 (2026-12-10): `go test -race -gcflags='github.com/kazzmir/opus-go/...=-d=checkptr=0' ./...`,
    `go vet ./...`, `npm --prefix web test`, direct·forced local TURN E2E에서 합성 440 Hz PCM encode/decode·PLC, malformed frame, 8-frame host queue,
    native viewer sequence gap/duplicate/late handling, serialized reconnect audio queue flush,
    RTP write 정체 중 mute/disconnect 변경과 audio track unbind가 잠금에 막히지 않는지,
    연결 generation이 오래된 미전송 프레임을 무효화하는지,
    Windows viewer mute·stream attachment 단위 시험,
    browser AudioContext track signal with zero-gain monitor, local/host mute, host mute 시 실제 silence RTP와 unmute 재개,
    same-stream A/V, disconnect/signaling reconnect를 direct 및 forced local TURN에서 확인했습니다.
    실제 macOS ScreenCaptureKit 권한·시스템 출력 capture,
    native AVAudioEngine/Windows WebView2 기기 재생 및 측정 지연은 확인하지 않아 작업을 미완료로 유지합니다.
    세부 명령·결과는 `docs/validation.md`에 남깁니다.
  - PR #92 병합 기록: 최신 head `468ad96a29b9eddd5b2fccc6fa73440524a10ef8`의 [8차 독립 재리뷰](https://github.com/zxcv859500/Aerodesk/pull/92#issuecomment-7586944384)는 실행 가능한 발견 사항이 없다고 확인했습니다. PR run [#511 attempt 2](https://github.com/zxcv859500/Aerodesk/actions/runs/48551361537)의 Linux·Windows·macOS job이 모두 통과했고, squash merge commit `50ac36de666eba3ddac4e15c861a86e0f02780e1`로 병합된 뒤 `origin/main`에서 같은 SHA를 확인했습니다. 이 근거는 가상 검증 범위만 충족하므로 AD-037은 미완료로 유지합니다.

- [x] **AD-038 · macOS·Windows 설치 절차 단순화 — 완료 (가상 패키징 검증)**
  - 선행: AD-034와 AD-035의 native client 패키징.
  - 범위: 개발 도구 설치와 터미널 빌드 없이 macOS·Windows 사용자가 앱을 설치하고 실행·제거할 수
    있는 배포 패키지와 함께, 다운로드부터 첫 실행까지 쉽게 따라갈 수 있는 짧은 단계별 설치 안내를
    제공합니다. 재설치/업데이트가 pairing·자격 증명 같은 사용자 데이터를
    의도치 않게 지우지 않도록 동작을 정하고, Windows WebView2와 macOS 권한 요청을 설치·첫 실행
    흐름에 안내합니다.
  - 가상 완료 기준: CI에서 두 OS 패키지를 만들고, 깨끗한 가상 runner에서 설치·필수 파일 확인·제거,
    pairing 데이터와 OS 보안 저장소 보존을 자동 확인합니다. Windows에서는 WebView2 Runtime 설치 여부를
    hosted runner에 등록된 Runtime을 미설치 상태로 바꾸어 bootstrapper 설치 경로를 확인한 뒤, 설치된 앱의
    WebView2 페이지 초기화도 검증합니다. macOS hosted runner는 headless Intel 환경이어서 arm64 앱 UI 실행은 제외하고 DMG mount,
    앱 복사·교체·제거와 번들 검사를 확인합니다. 설치 파일 서명·공증과 SmartScreen/Gatekeeper 신뢰는
    AD-008의 외부 인증서 조건으로 남기며, 서명되지 않은 빌드를 일반 배포용 완료로 취급하지 않습니다.
  - 패키지 설계: macOS는 앱 번들을 DMG에서 Applications로 복사하고 Windows는 사용자 범위 설치 프로그램을 사용합니다. 두 제거 흐름은 OS 보안 저장소와 페어링 목록을 보존합니다. [간편 설치 안내](docs/installation.md)를 추가했습니다.
  - 완료 근거 (2026-12-10): PR [#93](https://github.com/zxcv859500/Aerodesk/pull/93)의 최종 head
    `e6ae7bc0fbc00b61036c61f940e05b43047698a2`에서 독립 4차 리뷰는 실행 가능한 발견 사항이 없다고
    확인했습니다 ([리뷰 기록](https://github.com/zxcv859500/Aerodesk/pull/93#issuecomment-7589782156)).
    같은 head의 Actions run [#516](https://github.com/zxcv859500/Aerodesk/actions/runs/48571028217)에서
    Linux·Windows·macOS job이 모두 성공했습니다. Windows 설치·업데이트·제거, WebView2 준비 상태,
    pairing 데이터·Credential Manager 보존과 macOS DMG mount·복사·교체·제거 및 pairing 파일·격리된
    Keychain 보존을 검사했습니다. 수동 배포 run [#518](https://github.com/zxcv859500/Aerodesk/actions/runs/48573258805)
    도 세 job 모두 성공해 `AeroDesk-windows-x64-installer`와 `AeroDesk-macos-arm64-installer` artifact를
    생성했습니다. 두 artifact는 하루 보관입니다. Cloud shell에서 별도 archive 다운로드는 저장소 redirect가
    HTTP 403을 반환해 직접 열어보지 않았으며, 파일 내용 검증은 위 runner lifecycle 검사 결과에 한정합니다.
    headless Intel macOS runner라 arm64 SwiftUI 앱 GUI launch는 제외했습니다. WebView2 bootstrapper의
    재시작 코드 `3010`은 소스에서 `NeedsRestart` 전달을 확인했으나 CI에서 강제 실행하지 않았습니다.
    PR은 squash merge commit `48e0771c490e3fbfba211e86dec8f28b78a61b20`으로 병합됐고 `origin/main`에서
    같은 SHA를 확인했습니다. 서명·공증 및 SmartScreen/Gatekeeper 신뢰는 AD-008에 남습니다.

- [x] **AD-039 · 다운로드·쉬운 설치·첫 실행 경로 단순화 — 완료 (v0.1.0 unsigned preview 공개 다운로드 검증)**
  - 선행: AD-038의 macOS·Windows 설치 패키지.
  - 배경: 현재 설치 파일은 사용자가 GitHub Actions workflow를 직접 실행하고, 하루 뒤 만료되는 OS별
    artifact를 찾아 내려받아야 합니다. Windows 첫 PC 등록은 PowerShell에서 pairing 명령도 실행해야 합니다.
  - 범위: 사용자가 지원 OS에 맞는 최신 설치 파일을 한 곳에서 바로 찾고, 다운로드부터 설치 후 첫 PC 등록까지
    터미널이나 개발 도구 없이 따라 하도록 배포 진입점과 OS별 짧은 번호 단계 설치 안내를 제공합니다.
    안내에는 내려받을 파일, 설치 단계, 첫 실행에서 할 일, 업데이트·제거 방법을 쉬운 표현으로 설명합니다.
    Windows 첫 pairing에는 터미널 명령이 필요 없도록 앱의 첫 실행 흐름을 개선합니다. 기존 pairing 데이터와
    OS 자격 증명은 업데이트·제거 과정에서 보존합니다.
  - 가상 완료 기준: 버전·OS·아키텍처별로 재사용 가능한 다운로드 경로와 설치 파일 무결성 정보를 제공하고,
    새 Windows/macOS 가상 환경에서 OS별 쉬운 설치 안내를 따라 설치·업데이트·제거·첫 실행을 검증합니다. Windows pairing
    UI는 자동화 가능한 UI 및 가짜 directory 응답으로 성공·만료 코드·네트워크 오류를 검증하고, 저장된
    pairing identity를 확인합니다. 서명·공증과 SmartScreen/Gatekeeper 신뢰는 AD-008에 남기며, 미서명 파일을
    일반 배포 완료로 취급하지 않습니다.
  - 구현·가상 검증 (2026-12-10): PR [#94](https://github.com/zxcv859500/Aerodesk/pull/94)의
    head `84de257e1801202fb26678130d6500e62727fb9d`에서 Windows GUI pairing, Release 다운로드 진입점,
    SHA-256 목록 생성, OS별 쉬운 설치 안내를 구현했습니다. 1회 코드는 CLI helper 표준 입력으로만 전달하고
    프로세스 인수나 저장 데이터에 넣지 않습니다.
  - 독립 리뷰: 1차 리뷰는 만료 초대의 HTTP 404와 UI의 잘못된 HTTP 400 기대를 지적했습니다
    ([기록](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591791877)). 코드를 404로 수정하고
    해당 UI case도 404를 주도록 바꿨습니다. 같은 리뷰어는 수정 head `db540a43e383c9c1374f9f07c8ecc0f87f1f5e18`에서
    추가 실행 가능 발견 사항이 없음을 확인했습니다
    ([재리뷰](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591791233)).
    AD-039 설치 안내 조건을 명확히 한 최종 head 재리뷰도 발견 사항이 없었습니다
    ([기록](https://github.com/zxcv859500/Aerodesk/pull/94#issuecomment-7591854675)).
  - CI·병합: Actions PR run [#524](https://github.com/zxcv859500/Aerodesk/actions/runs/48585550292)에서
    Linux·Windows·macOS job이 모두 성공했습니다. Windows runner의 WPF build/UI Automation, pairing 성공·404·
    network error·retry, installer 설치·업데이트·제거 및 사용자 데이터 보존 검사를 통과했습니다. macOS runner의
    Swift/Core 계약 테스트, Apple Silicon 앱·DMG build와 mount·복사·교체·제거 검사가 통과했습니다.
    headless macOS GUI launch는 확인하지 않았습니다. 같은 head의 수동 run
    [#525](https://github.com/zxcv859500/Aerodesk/actions/runs/48587785768)은 세 OS build/test와 artifact 다운로드,
    `SHA256SUMS` 생성을 검증했습니다. 두 installer checksum이 모두 `OK`였습니다. 확인한 임시 artifact 두 개는
    Actions 저장 공간을 아끼기 위해 삭제했습니다. PR은 squash merge commit
    `6df62a410567341872e5fae45ec4d53d09bb849d`로 병합됐고 `origin/main`에서 같은 SHA를 확인했습니다.
  - 공개 다운로드 완료 (2026-12-11): `v0.1.0` annotated tag는 main에 병합된
    `0cf4a337e03d1804327944a1298ad507b8532dcd`를 가리킵니다. Actions run
    [#48707000441](https://github.com/zxcv859500/Aerodesk/actions/runs/48707000441)에서 Linux·Windows·macOS build,
    Windows UI/설치 수명주기, macOS headless contract/DMG 수명주기, 두 설치 파일 체크섬 검증과
    `publish-release`가 모두 통과했습니다. GitHub의 공개
    [v0.1.0 unsigned preview Release](https://github.com/zxcv859500/Aerodesk/releases/tag/v0.1.0)는 draft가 아니고
    prerelease이며 Windows `.exe`, Apple Silicon `.dmg`, `SHA256SUMS`를 제공합니다. 인증 없이 공개 다운로드 URL로
    세 파일을 내려받아 `sha256sum -c SHA256SUMS`가 두 설치 파일 모두 `OK`임을 확인했습니다.
    Windows installer는 53,012,252 bytes, macOS DMG는 6,677,870 bytes였습니다. 서명되지 않은 preview임을
    Release 설명에 고지했습니다. 이로써 공개 다운로드·무결성·가상 설치 경로 기준은 충족되어 AD-039를 완료합니다.
    package signing/notarization 및 SmartScreen/Gatekeeper 신뢰는 AD-008에 남습니다.
  - 추가 공개 Release (2026-12-22): `v0.1.1` annotated tag는 main commit
    `3dca3e4c678abe618effbe53d61727be5a08188c`를 가리킵니다. Actions run
    [#51181275645](https://github.com/zxcv859500/Aerodesk/actions/runs/51181275645)에서 Linux·Windows·macOS build/test,
    Windows installer lifecycle, macOS DMG lifecycle, release asset checksum 검증과 `publish-release`가 모두 성공했습니다.
    공개 [v0.1.1 unsigned preview Release](https://github.com/zxcv859500/Aerodesk/releases/tag/v0.1.1)는 prerelease입니다.
    Windows installer와 Apple Silicon macOS DMG, `SHA256SUMS`를 공개 URL에서 내려받아 checksum을 다시 확인했습니다.
    Windows installer SHA-256은 `d2ec3575136e32a4783909681370e3394f770f90e9a8ef75ed1bf56fcb6a6d20`,
    macOS DMG SHA-256은 `5674cdf9fbf5d0b70a019836288f63c6fd1ce1fbda2ce7ee9752ec03aa182a13`입니다.
    서명·공증과 SmartScreen/Gatekeeper 신뢰는 계속 AD-008에 남습니다.

WindowServer 그리기 명령 전송, 별도 로그인 세션, FileVault 부팅 전 접속은
**현재 설계 범위 밖**입니다. 커널 드라이버를 추가한다고 이 기능들이 자동으로
가능해지는 것은 아닙니다. 드라이버 필요성 판단은 AD-007에서 관리합니다.

## 완료한 기반 작업

- [x] SwiftUI 호스트, ScreenCaptureKit/VideoToolbox 연동 소스, Go WebRTC 엔진 구현.
- [x] 중개 서버 인증, 임시 TURN 자격 증명, 입력 검증, 제한된 프레임 큐 구현.
- [x] PC 카드·추가/편집·검색과 별도 원격 세션 UI, Mac의 `이 Mac / 설정` 화면 구현.
- [x] Go race 검사·정적 검사와 브라우저 입력/통계·복구·클립보드 단위 테스트 11개 통과.
- [x] 합성 H.264 영상의 직접 연결/TURN 강제 경유 디코딩·입력·재접속 시험 통과.
- [x] Docker 이미지, Compose/Caddy 구성과 coturn 기동 검증.
- [x] macOS arm64 앱 빌드·ad hoc 서명·ZIP 생성·앱 UI 실행 확인.
  근거: [701a469의 CI](https://github.com/zxcv859500/Aerodesk/actions/runs/47068303683).

세부 검증 방법은 [검증 계획](docs/validation.md), 설계 범위는
[구조와 보안](docs/architecture.md)을 참고합니다. 진행 상태는 이 파일에서 관리합니다.
