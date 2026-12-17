# AeroDesk

**macOS 14 이상·M2 이상 Mac을 Windows/macOS 브라우저에서 조작하는 원격 데스크톱 개발용 MVP입니다.**
Mac의 ScreenCaptureKit과 VideoToolbox 하드웨어 H.264 인코더를 사용하고,
WebRTC로 영상과 입력을 전송합니다. 인터넷 연결을 위한 HTTPS 연결 중개 서버와
TURN 서버 배포 구성을 포함합니다.

남은 작업과 진행 상태는 **[TODO.md](TODO.md)**에서 관리합니다.

Windows와 Apple Silicon Mac 패키지 설치·업데이트·제거 방법은 **[설치 안내](docs/installation.md)**를 참고하세요.
검증된 버전 태그 빌드의 사용자용 설치 파일은 [GitHub Releases](https://github.com/zxcv859500/Aerodesk/releases)에 공개됩니다.

> Mac 앱 소스와 빌드 스크립트를 제공합니다. Linux의 프로토콜/브라우저 테스트와
> 실제 Mac의 캡처·하드웨어 인코딩·권한·입력 검증은 별개입니다. 실제 Mac에서의
> 기능 검증 및 RDP/VNC 대비 성능 측정 전에는 제품 수준의 안정성이나 지연 개선을
> 보장하지 않습니다. 이 저장소만 생성하면 인터넷 서비스가 자동 개통되지는 않습니다.

## 구현 범위

| 구성 | 역할 |
| --- | --- |
| macOS SwiftUI 앱 | 디스플레이 선택, 화면 캡처 권한 확인, 하드웨어 영상 압축, 입력 제어, 로컬 공유 중지 |
| Go 호스트 엔진 | WebRTC 영상 전송, 입력 검증, 키프레임 요청, 연결 상태 관리 |
| 브라우저 클라이언트 | 현재 MVP의 영상 보기, 명시적으로 활성화하는 마우스·키보드 제어, 품질 선택, 연결 통계 |
| 연결 중개 서버 | 호스트 등록 인증, 세션 인증, SDP 교환, 임시 TURN 자격 증명 발급 |
| 배포 구성 | Caddy HTTPS와 coturn. Mac은 서버로 외부 연결하므로 Mac 쪽 공유기 포트 포워딩 불필요 |

영상은 직접 연결을 우선 시도하고, 직접 연결할 수 없으면 설정된 TURN 서버를
경유합니다. WebRTC 영상은 DTLS-SRTP, 입력은 DTLS 데이터 채널로 암호화됩니다.
영상은 H.264 4:2:0, 최대 1920×1080·60fps를 목표로 합니다. 실제 프레임률과
전송량은 화면 변화, 하드웨어, 브라우저, 네트워크 상태에 따라 달라집니다.

## RDP와의 차이

현재 앱은 커널 드라이버나 독립적인 원격 로그인 세션을 만들지 않습니다. 로그인한
사용자의 선택된 디스플레이를 공유합니다. 화면을 전혀 전송하지 않는 방식도
아닙니다. 프레임 간 변화가 압축되는 영상 코덱과 실시간 전송을 이용합니다.

RDP 역시 구성에 따라 H.264 YUV420/YUV444 영상 인코딩을 사용합니다. 따라서 커널 모드인지
여부만으로 성능을 판단하지 않고, 입력 후 화면 변화까지의 지연·전송량·텍스트
가독성을 같은 조건에서 비교해야 합니다.
[Apple ScreenCaptureKit](https://developer.apple.com/documentation/screencapturekit),
[Microsoft RDP 그래픽 코덱 협상](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-rdpegfx/31c6e2b1-335b-4a75-9454-bb2309958c21).

목표는 **정의된 지원 조건에서 Windows RDP 수준의 반응성**이며, 현재는 미검증입니다.
별도 커널 드라이버의 필요성도 아직 입증되지 않았습니다. 먼저 구간별 지연과
동일 품질의 RDP 비교를 측정하고, 확인된 병목에 따라 전송·클라이언트·캡처 경로를
개선합니다. [판정 계획](docs/validation.md#성능-비교)과 [설계 판단](docs/architecture.md#커널-드라이버와-rdp-성능-목표)을 참고하세요.

## 시작하기

### 1. 인터넷 서버 준비

공인 IPv4가 있는 Linux VPS, DNS 이름, Docker Engine/Compose가 필요합니다.
[인터넷 배포 안내](docs/deployment.md)를 따라 서버를 배포합니다. 예제는
`https://desk.example.com`에서 브라우저 클라이언트와 WSS 연결 중개를 제공합니다.

### 2. Mac 앱 빌드

Mac에 Xcode Command Line Tools 또는 Xcode, Go 1.27.5 이상이 필요합니다.
사용하려는 Xcode를 `xcode-select`로 선택한 후 저장소 루트에서 실행합니다.

```sh
git clone https://github.com/zxcv859500/Aerodesk.git
cd Aerodesk
./scripts/build-macos.sh
open dist/AeroDesk.app
```

출력은 Apple Silicon용 `dist/AeroDesk.app`입니다. 기본 서명은 로컬 개발용
ad hoc 서명입니다. 타인에게 일반 배포할 때는 Developer ID 서명과 Apple 공증을
별도로 수행해야 합니다. 빌드된 앱을 동일한 위치에서 사용하고 macOS가 요청하는
**화면 및 시스템 오디오 녹음/화면 기록** 권한을 허용하세요. 키보드·마우스
제어에는 **손쉬운 사용** 권한도 필요합니다. 권한 설정 명칭은 OS 버전에 따라
다를 수 있으며, 권한 변경 후 앱 재실행이 필요할 수 있습니다.

### 3. 원격 연결

1. Mac 앱의 **설정 → 서버 연결**에 배포한 서버 주소와 호스트 등록 키를 입력합니다. 호스트 등록 키는
   서버의 `AERODESK_HOST_KEY` 값이며 접속자에게 주는 세션 링크와 다릅니다.
2. **이 Mac**에서 디스플레이를 선택하고 공유를 시작합니다. 화면과 입력은 현재 로그인한 사용자에게 적용됩니다.
3. 현재 MVP에서는 앱에서 접속 링크를 복사해 Windows/macOS의 Chrome 또는 Edge에서 엽니다.
   PC 카드의 **연결**을 누르면 원격 화면이 열립니다. 직접 등록할 때는 **PC 추가**에서
   이름과 연결 링크를 입력합니다. 카드를 편집·제거하거나 이름으로 검색할 수 있습니다.
4. 기본 상태는 보기 전용입니다. 조작하려면 Mac과 브라우저 양쪽에서 제어를 허용합니다.
5. 종료할 때 Mac 앱에서 공유를 중지합니다. 다시 시작하면 새로운 세션 링크가 발급됩니다.

접속 중에는 창 전체에 원격 화면과 작은 툴바가 표시됩니다. 품질과 통계는 툴바의
**세션 옵션**에 있습니다. PC 목록과 접속 키는 현재 탭 메모리에만 보관하며,
브라우저 저장소에 저장하지 않습니다.

접속 링크는 세션의 비밀번호와 같습니다. 링크의 `#` 뒤 값은 서버 HTTP 요청
URL에 포함되지 않으며, 브라우저가 읽은 뒤 주소창에서 제거합니다. 링크를 받은
사람은 활성 세션에 접속할 수 있으므로 필요한 접속자에게만 전달하세요.

### 기기 페어링 및 목록

macOS 앱의 **기기** 화면에서 호스트의 1회 페어링 코드를 만들고, 다른 기기에서 받은 코드를
입력해 이 Mac의 등록 PC 목록에 추가할 수 있습니다. 호스트는 요청을 명시적으로 승인하거나
취소합니다. 목록은 이 Mac 사용자 계정의 Application Support에 공개키와 표시 이름만 저장하며,
개인키는 Keychain에 둡니다. 페어링은 기기 등록·관리 기능이며 기존 원격 세션 링크를 대체하지
않습니다.

Windows 앱에서 **PC 추가**를 눌러 등록할 수 있습니다. 호스트 승인·취소 같은 관리 작업과 CLI 사용법은
아래 명령을 참고하세요. 호스트 등록은 환경에 `AERODESK_HOST_KEY`를 설정한 뒤 실행합니다. 호스트 키는
명령행 인수로 전달하지 않습니다.

```powershell
$env:AERODESK_HOST_KEY = '<서버 AERODESK_HOST_KEY>'
.\build\aerodesk-client.exe host invite --directory https://remote.example.com/api/directory
.\build\aerodesk-client.exe host devices --directory https://remote.example.com/api/directory
.\build\aerodesk-client.exe host approve --directory https://remote.example.com/api/directory --pair-id '<PAIR_ID>'
.\build\aerodesk-client.exe host revoke --directory https://remote.example.com/api/directory --pair-id '<PAIR_ID>'
.\build\aerodesk-client.exe pair --directory https://remote.example.com/api/directory --name "Office Mac"
.\build\aerodesk-client.exe devices
.\build\aerodesk-client.exe forget --pair-id '<PAIR_ID>'
```

CLI `pair` 실행 뒤 코드를 프롬프트에 붙여 넣습니다. Windows private identity는 현재 사용자의
Credential Manager에 저장되고, PC 목록에는 pair ID·host public key·서버 주소·표시 이름만
저장됩니다. `forget`은 이 PC의 로컬 목록만 지우며 호스트의 승인 상태를 취소하지 않습니다.

## 개발 및 검증

```sh
go build -o build/aerodesk-engine ./cmd/aerodesk-engine
go build -o build/aerodesk-client ./cmd/aerodesk-client
go test -race ./...
go vet ./...
npm --prefix web test
```

로컬 HTTP 연결 중개 서버는 `AERODESK_HOST_KEY` 환경 변수를 설정한 뒤
`./build/aerodesk-engine relay --listen 127.0.0.1:3000`으로 실행합니다. 실제 원격
사용은 HTTPS/WSS를 사용합니다. HTTP/WS 예외는 루프백 개발 환경용입니다.

GitHub Actions와 Azure Pipelines 설정은 Linux·Windows 테스트, Apple Silicon
macOS 앱 빌드, 각 운영체제의 합성 WebRTC 경로를 수행하도록 구성되어 있습니다.
워크플로 파일이 있다는 것은 CI가 이미 실행·통과했다는 뜻은 아닙니다. Mac
하드웨어 및 인터넷 경유 검증 항목은 [검증 계획](docs/validation.md)에 있습니다.

## 현재 제한

- 별도 사용자 세션, 로그인 화면, FileVault 잠금 해제, 잠자기 해제는 지원하지 않습니다.
- 오디오, 파일 전송, 클립보드 동기화, 무인 영구 접속은 구현하지 않았습니다.
- 한 호스트에 한 접속자, 선택한 디스플레이 하나를 공유합니다.
- H.264 4:2:0은 작은 글자나 색이 있는 글자의 가독성이 AVC444/무손실 전송과 다릅니다.
- 브라우저/OS가 예약한 일부 단축키는 원격 Mac으로 전달되지 않습니다.
- 물리 키 코드 기반 제어입니다. 한글 IME·키보드 배열·다중 디스플레이 배율은 실제 Mac 검증이 필요합니다.
- 기본 배포 예제의 TURN은 UDP/TCP 3478입니다. 443만 허용하는 네트워크에는 별도 TURN/TLS 구성이 필요합니다.
- TURN 자격 증명은 12시간 유효하며, 긴 세션은 재접속해 갱신해야 합니다.
- 연결 중개 서버는 신뢰 경계에 포함됩니다. 계정·MFA·독립적인 장치 키 검증·감사 시스템은 없습니다.
- 브라우저 viewer의 PC 목록은 현재 탭 메모리와 일회성 세션 링크를 사용합니다. Native 앱 목록은
  OS 사용자 계정에 저장되며, Windows 호스트의 pairing 승인·취소 및 저장 기기 제거는 CLI로 수행합니다.

자세한 내용: [구조와 보안](docs/architecture.md) · [프로토콜](docs/protocol.md) ·
[인터넷 배포](docs/deployment.md) · [검증 계획](docs/validation.md).
