# 전용 네이티브 클라이언트 아키텍처 조사

이 문서는 Windows RDP처럼 **장치 목록에서 Mac을 선택하고 전용 앱에서 원격
세션을 시작하는 흐름**을 AeroDesk에 추가하기 위한 AD-025의 설계 결과입니다.
이 작업은 AD-001의 ScreenCaptureKit·TCC·실기기 캡처 검증과 분리합니다.

## 결론

현재 relay와 WebRTC 미디어·제어 데이터 채널은 재사용할 수 있습니다. 그러나
현재의 브라우저 viewer를 네이티브 앱으로 포장하는 것만으로는 요구사항을
충족하지 못합니다. 다음 경계를 유지하는 방식으로 구현합니다.

1. **공유 전송 계층**: signaling, ICE/TURN, WebRTC H.264 수신, `control` 데이터
   채널, 입력·클립보드·telemetry 계약을 공통 클라이언트 코어로 분리합니다.
2. **플랫폼 어댑터**: Windows/macOS 앱은 장치 목록·세션 화면·키보드/포인터
   이벤트·클립보드·권한 및 네이티브 비디오 렌더러를 담당합니다.
3. **서비스 계층**: 일회성 링크를 장치 목록으로 대체할 등록·페어링·권한·상태
   조회 API와 세션 수명주기를 추가합니다. 장치 비밀은 서버가 아닌 OS 보안
   저장소에 둡니다.

네이티브 클라이언트가 연결된다고 해서 Windows RDP와 기능·성능이 같아지는 것은
아닙니다. 화면 캡처, 입력, 재접속, 외부망, RDP 비교는 각각 기존 작업 ID의
완료 기준으로 판정합니다.

## 현재 구현에서 재사용 가능한 부분

| 영역 | 현재 근거 | 네이티브 클라이언트에서의 처리 |
| --- | --- | --- |
| 미디어 | Go host가 Pion WebRTC로 H.264 RTP를 전송하고, viewer가 recvonly 트랙을 수신 | signaling 이후 동일한 H.264/WebRTC 미디어 계약을 사용 |
| 입력 | `docs/protocol.md`의 `pointer`, `key`, `wheel`, `release`, `quality` | UI 이벤트를 같은 제한·정규화 규칙으로 변환 |
| 클립보드 | `clipboard-get`, `clipboard-set`, host pipe의 `clipboard-text` | 플랫폼 클립보드 UI와 같은 명시적 요청/응답을 사용 |
| 복구 | viewer의 새 PeerConnection/offer와 host의 bounded reconnect | 코어가 세션 상태를 관리하고 플랫폼 UI가 재시도·취소를 제공 |
| 측정 | frame ID, RTP timestamp, 표시 callback telemetry | 네이티브 렌더러의 수신·표시 시각을 별도 adapter로 기록 |
| relay | `ready`, `peer-joined`, SDP offer/answer, `peer-left`, TURN 발급 | 기존 WebRTC 연결의 하부 전송으로 유지하되 client 인증을 확장 |

반대로 `web/app.js`의 DOM, `requestVideoFrameCallback`, URL fragment에서 읽는
`room/token`, 브라우저 Origin 검사, 브라우저의 fullscreen·clipboard 권한은
공통 코어의 계약이 아닙니다.

## 재사용할 수 없는 현재 계약

### 1. 장치 목록과 등록

현재 PC 목록은 `web/app.js`의 탭 메모리 배열이며, 연결 정보는 수동으로 입력한
세션 링크입니다. Mac 앱은 공유를 시작할 때마다 새로운 room/token을 만들고
접속 링크를 복사합니다. 이 구조에는 장치 ID, 표시 이름, 소유자, 온라인 상태,
마지막 확인 시간, 권한 범위, 취소된 자격 증명이 없습니다.

전용 앱에는 다음 논리 모델이 필요합니다.

```text
Device (client-local PC-list entry)
  id: paired host's stable device identifier
  displayName: user-editable name stored on this client
  platform/capabilities: host metadata cached locally from the authenticated pairing/session handshake
  presence: offline | waiting | busy | error + lastSeen, fetched from the pair directory
  credentialRef: local OS secure-storage reference for device key material, never a bearer token

Session
  id: server-issued ephemeral session
  deviceID/clientID
  state: requesting | waiting | negotiating | connected | ended | failed
  permissions: view, control, clipboard
  expiresAt / reason
```

장치 목록은 client OS 사용자별로 저장하며 다른 client로 동기화하지 않습니다. 사용자가
정하는 표시 이름과 host 플랫폼·capability 캐시는 client에 저장합니다. 서비스의 pair
디렉터리는 `hostDeviceID`, `clientDeviceID`, 공개키, pair 상태, presence/lastSeen, 취소
상태만 보유합니다. 미디어 세션은 별도의 화면과 수명주기를 가지며, 목록에 보인다는 것을
세션 연결 가능 또는 화면 캡처 가능의 증거로 취급하지 않습니다.

#### AD-010 저장 범위 결정

현재 브라우저 viewer는 PC 이름, room/token, TURN 전용 설정을 탭 메모리에만
둡니다. 새로고침이나 탭 종료 후에는 목록을 다시 만들어야 합니다. 연결 키
입력란은 편집창을 닫을 때 비우며, localStorage·sessionStorage·IndexedDB·Cache
Storage나 cookie jar에는 자격 증명이나 PC 목록을 기록하지 않습니다. 공유 링크를
URL hash로 열면 앱이 현재 history entry를 credential 없는 URL로 바로 교체합니다.

브라우저 viewer에서는 이 임시 저장 경계를 유지합니다. room/token은 공유 중인
세션에 접근하는 bearer 자격 증명이고, 같은 출처의 JavaScript는 브라우저 저장소에
있는 값을 읽을 수 있습니다. 현 viewer에는 OS Keychain 또는 Windows Credential
Manager에 비밀을 맡기는 native bridge가 없으므로, bearer 자격 증명을 브라우저에
영구 저장하지 않습니다. 브라우저 새로고침 후 다시 연결하려면 호스트에서 새 링크를
받거나 현재 공유 링크를 다시 입력해야 합니다.

전용 native client의 등록된 PC 목록은 OS 사용자별로 유지합니다. 목록의 각 호스트는
host와 client 사이의 승인된 기기 페어에 대응합니다. 표시 이름과 host 플랫폼·capability
정보는 각 client에 저장하고, 다른 client의 목록과 동기화하지 않습니다. 서비스의 pair
디렉터리는 페어별 presence와 `lastSeen`만 제공합니다. 각 native client와 host의 개인키는
각각 macOS Keychain 또는 Windows CNG/자격 증명 저장소에 저장합니다. 서버의 native pair
디렉터리에는 기기 ID, 공개키, 페어 상태, presence/`lastSeen`, 취소 상태만 두며 개인키,
사용자 계정, room/token을 디렉터리 정보로 저장하지 않습니다.

현재 브라우저 등록은 호스트가 만든 세션 링크를 사용자가 수동으로 붙여넣는 방식이며,
브라우저 저장 경계는 그대로 유지합니다. 서비스 디렉터리와 native pairing 관리 흐름은 아래
[AD-027](../TODO.md) 절에 정리합니다. 이 pairing 등록 정보는 기존 browser session link와
아직 연결되지 않았으며, native session transport도 별도 범위입니다.

#### AD-011 인증·페어링 범위 결정

- Native client에는 공유 링크 외의 장치 인증이 필요합니다. 장기 bearer 링크를 PC 목록에
  저장하지 않고, client와 host의 장치 키 및 host가 승인한 페어를 사용합니다.
- 모든 페어링은 만료가 짧고 한 번만 사용할 수 있는 pairing code와 host 앱 사용자의
  명시적 승인을 모두 요구합니다. 승인된 키와 페어는 host가 취소할 수 있어야 합니다.
- 첫 native 버전에는 중앙 사용자 계정·외부 identity provider·client 간 PC 목록 동기화를
  넣지 않습니다. 목록은 각 client의 OS 사용자 영역에 저장하며, 새 client는 각 host에서
  따로 승인받습니다. client 분실 시 계정 복구 대신 host에서 다시 페어링합니다.
- 서버의 권한 단위는 사용자 계정이 아니라 승인된 `hostDeviceID`–`clientDeviceID` 페어입니다.
  서버는 공개키와 페어·presence·취소 상태만 보유합니다. 계정 기반 소유권, 기기 간 목록
  동기화, 로그인 복구가 필요해지면 별도 범위 결정 후 추가합니다.
- 이 결정은 RDP 계정 로그인, NLA, MFA, 기업 정책·감사와의 동등성을 뜻하지 않습니다.
  무인 접속 여부는 AD-012 범위 결정에 남깁니다.

### 2. 인증과 페어링

현재 host 인증은 relay의 단일 `AERODESK_HOST_KEY`, viewer 인증은 링크에 담긴
대칭 bearer `room/token`입니다. Native client가 `Origin` 헤더를 생략하면 현재
relay의 viewer 조건에도 거부됩니다. 이 링크를 장치 목록에 장기 저장하는 것은
RDP형 제품의 등록·취소·권한 모델이 아닙니다.

구현 시에는 다음 순서의 별도 pair 흐름이 필요합니다.

1. host와 client가 짧은 수명의 pair code로 서로의 공개키를 교환합니다. pair code는
   특정 `hostDeviceID`/`clientDeviceID` 관계와 승인 세션에 묶고, 짧은 만료·일회 사용으로
   제한합니다. host 앱 사용자는 매 pair 요청을 명시적으로 승인해야 합니다.
2. 각 장치는 OS 보안 저장소에 비밀키를 만듭니다. 서버 pair 디렉터리에는
   `hostDeviceID`/`clientDeviceID`, 두 장치의 공개키, pair 상태와 취소 상태만 저장하며,
   owner account나 별도 소유자 관계는 두지 않습니다. 표시 이름과 host metadata cache는
   각 client에 저장하고 presence/lastSeen은 pair별 서비스 정보로 제공합니다.
3. 서버는 등록된 공개키로 client의 device ID, client ID, nonce, 만료 시각,
   pair 승인 ID 서명을 검증합니다. host는 승인된 pair와 서버 서명 authorization을
   검증한 뒤 challenge에 서명해 자신의 장치 키를 확인합니다. Authorization 서명은
   session ID, client/host ID, pair ID, client/host의 fresh nonce, 승인 상태와
   만료 시각을 보호하며 host는 각 claim을 대기 중인 요청과 대조합니다. Pair 승인은
   세션 요청 자격만 부여하고, host는 매 세션 요청을 별도로 승인해야 합니다.
4. client와 host는 서로 다른 fresh nonce와 session ID를 포함해 상호 검증하며,
   서버는 device ID/client ID/session ID를 짧은 세션 자격 증명에 바인딩합니다.
   nonce·pair code 재사용, 만료된 승인, 취소된 키, 이미 종료된 세션은 거부합니다.
5. 서버는 해당 pending session의 host 승인 뒤에만 TURN 자격 증명과 세션 자격 증명을
   발급합니다. 키
   교체는 새 공개키를 별도 승인으로 등록한 뒤 이전 키를 폐기하는 순서로 하고,
   세션 자격 증명은 room/token과 분리해 만료·취소·재발급을 지원합니다.

AD-011은 첫 native 버전에 계정 제공자를 두지 않기로 결정했습니다. Pair UI, OS 키 저장소,
session auth와 native transport 통합은 AD-027에 남깁니다. 공개키 디렉터리의 첫 backend
단계는 아래에 기록합니다. 실제 서비스 배포와 외부망 검증은
AD-003/AD-004/AD-008 및 후속 작업의 외부 환경 조건으로 남깁니다.

### AD-027 서비스 디렉터리 구현 단계

첫 서버 단계는 `POST /api/directory/v1/...` JSON API를 제공합니다. Host는 새 Ed25519
identity key를 만든 뒤 `AERODESK_HOST_KEY` bearer를 사용해
`/hosts/bootstrap`에 공개키를 등록합니다. 서버는 공개키 원문에서 SHA-256 소문자
hex `hostDeviceID`를 만들며 등록 요청에도 해당 공개키의 개인키 서명을 요구합니다.
이후 host 작업은 같은 개인키 서명으로 인증합니다. 공유
host key는 최초 등록에만 사용하며 디렉터리 파일이나 응답에 저장하지 않습니다.

Pair code는 host가 CSPRNG로 만든 24바이트 값의 padding 없는 base64url 문자열입니다.
host는 최대 5분의 만료와 `create-invitation` 서명을 포함해 `/pairings`에 등록합니다.
서버는 code의 SHA-256만 저장합니다. Client는 자체 공개키에서 만든 `clientDeviceID`와
`redeem-invitation` 서명으로 code를 교환하고 pending 상태의 pair를 만듭니다. 응답에는
host 공개키와 host가 서명한 invitation transcript가 포함되어 client가 pairing code로
발견한 host 키를 검증할 수 있습니다. 같은 요청을 복구할 수 있도록 서버는 request ID마다
code hash, client ID, pair ID와 원래 응답을 함께 보관합니다. Client는 같은 code와 device ID에서
동일한 redeem request ID를 계산하므로 응답 유실이나 로컬 저장 실패 뒤 다시 입력하면 기존 pair를
회수합니다. request ID를 다른 code나 client ID에 재사용하면 충돌로 거부합니다. 이 request ID와
응답은 pair 보존 기간 동안 replay 방지 상태에 남습니다. 캐시된 초대 서명은 원래 만료 시각이
지나도 검증하지만, 새로운 redeem은 만료된 code를 사용할 수 없습니다.
서버는 host identity 서명으로만
pending pair를 승인하거나 승인된 pair를 취소합니다. Client는 자신의 공개키로 pair
상태를 조회하고, host는 서명된 요청으로 device 목록을 읽습니다.

서명 입력은 UTF-8 문자열 `aerodesk-directory-v1`, action, 각 필드를 LF로 연결합니다.
일반 요청 ID와 pair ID는 16 random bytes를 소문자 hex로 표현합니다. Redeem 요청 ID는
`SHA256("aerodesk-directory-redeem-request-v1\n" + code + "\n" + clientDeviceID)`의
첫 16바이트를 소문자 hex로 표현해 재시도에서 동일한 값을 만듭니다. 서명 action과 필드 순서는
`bootstrap-host(requestID, hostDeviceID)`, `create-invitation(hostDeviceID, requestID, code, expiresAt)`,
`redeem-invitation(requestID, code, clientDeviceID)`, `pairing-approve/revoke(hostDeviceID, pairID, requestID)`,
`pairing-status(pairID, clientDeviceID, requestID)`, `list-devices(hostDeviceID, requestID)`,
`presence(hostDeviceID, requestID, issuedAt)` 순으로 고정합니다. Presence heartbeat도 host 서명을
요구하고 90초보다 오래된 서명 시각은 거부합니다. 마지막 heartbeat가 90초보다 오래되면
목록의 presence를 offline으로 계산합니다.

서비스는 공개키, pair 및 초대 상태, 초대 코드 hash, replay ID와 각 host 소유자 ID,
재시도 가능한 redeem 응답, presence/lastSeen과 작업 시각만 상태 형식 v2의 단일 JSON 파일에
저장합니다. v1 파일은 읽을 때 v2 메모리 상태로 올리고 이후 저장에서 v2로 기록합니다. 파일은
임시 파일에
기록·동기화한 뒤 원자적으로 교체하고,
POSIX에서는 상위 디렉터리도 동기화하며 Windows에서는 write-through 파일 교체를 사용합니다.
POSIX 파일 mode는 `0600`입니다. 저장소에는 1,024 host, 전체 4,096 invite(host별 128),
전체 4,096 pair(host별 256), 전체 replay ID 16,384개(host별 1,024) 상한이 있습니다.
일반 변경은 replay ID를 전체 12,288개 및 host별 768개까지 사용하고, 나머지 4,096개와
host별 256개 여유분을 pair 취소 요청에 둡니다. 따라서 한 host가 invite나 replay 용량을
모두 점유해 다른 host의 변경을 막을 수 없습니다. 초대와 만료된 replay ID는 다음 성공한
변경에서 정리합니다. 저장된 redeem 응답을 같은 요청 ID로 재전송할 때는 이미 등록된 응답만
반환하므로 새 replay quota를 차지하지 않고 상태 파일도 다시 쓰지 않습니다. 30일 지난
pending·revoked pair는 정리하고 승인된 pair는 자동 정리하지 않습니다. pair가 없는 host는 마지막
활동 이후 180일이 지나면 정리합니다. 상한에 닿은 변경 요청은 `503`으로 거부됩니다.

이 저장소는 단일 relay 프로세스용이며 동시 여러 replica의 잠금·합의나 백업을 제공하지
않습니다. 다중 replica로 배포하기 전에는 공유 트랜잭션 저장소로 교체해야 합니다. PR #82는
backend pairing 계약과 영속성을 제공했고, AD-030·AD-031은 macOS Keychain 및 Windows
Credential Manager adapter를 각각 검증했습니다. 해당 단계들은 native 앱의 등록 흐름을
연결하지 않았으며, 통합 흐름은 다음 절에서 설명합니다.

### AD-027 native pairing 관리 feature

`internal/directoryclient`는 `clientidentity.Identity`처럼 OS 보안 저장소에 키를 맡기는
signer interface를 사용해 host bootstrap, 초대 생성, client 초대 redeem, 명시적 승인·취소,
pair 상태·device 목록 조회와 presence heartbeat를 호출합니다. 각 요청은 서버의
`directory.SigningMessage` 계약을 사용합니다. 일반 요청 ID는 16-byte random 값이며 redeem은
같은 code·client ID에 재사용 가능한 deterministic ID를 사용합니다. 초대 코드는
24-byte CSPRNG 값이며, 만료는 최대 5분입니다.

Client는 HTTPS endpoint를 요구하고 loopback HTTP만 개발·가상 시험용으로 허용합니다. 상태 변경
POST의 redirect follow를 막아 요청을 다시 보내지 않고, 자동 재시도도 하지 않습니다. Bootstrap
bearer는 해당 요청의 Authorization header에만 넣으며, HTTP 오류 응답 본문은 오류에 복사하지
않습니다. Redeem 결과는 host 공개키에서 host ID를 다시 계산하고 host가 서명한 초대 transcript를
검증한 뒤에만 반환합니다.

이 API client는 AD-027의 구현 구성요소이며, 별도 PR 단위로 떼지 않습니다. 통합 feature는 macOS
SwiftUI 기기 화면과 Windows `aerodesk-client.exe`에서 host 초대, client redeem, 명시적 승인·취소,
로컬 PC 목록 및 상태 조회를 제공합니다. 초기 Windows 관리 흐름은 CLI로 구현했고, AD-035가 별도
WPF 세션 UI를 추가합니다. 두 경로는 각각 Keychain 및 Windows Credential Manager identity를 사용합니다.
macOS 앱 창이 열려 있는 동안 화면 선택과 무관하게 host presence와 요청 목록을 30초 간격으로
갱신하며, 서버는 heartbeat가 90초 넘게 없으면 host를 오프라인으로 표시합니다. Windows CLI host 명령은 실행 시
presence를 한 번 갱신합니다. native session signaling/media는 이 등록·관리 feature와 분리합니다.
가상·운영체제 CI는 실기기 간 pairing이나 외부망 동작을 확인하지 않으므로, 그 검증이 끝날 때까지
AD-027 전체는 미완료입니다.

### AD-033 paired-session authorization and relay

`POST /v1/sessions/challenge` and `/request` bind a client signature, approved pair, host/client IDs,
session ID, client/server nonces, request ID, and expiry. Hosts fetch pending requests with a signed
`/pending` request. Each response carries a fresh host nonce in a server-signed challenge; the host
verifies it with the directory's Ed25519 session public key and signs exactly one approve/deny decision
with its device identity. Approval creates separate `host` and `viewer` grants, both bound to the same
session claims and valid for at most one hour. An approved pair alone never receives relay credentials.

The directory signing seed is persisted separately from the JSON pairing state at
`<AERODESK_DIRECTORY_PATH>.session-key`; POSIX mode is restricted to owner access. Session and challenge
records remain in memory, so a directory process restart invalidates existing sessions. The API exposes
client-signed `/status`, host-signed `/active`, and host/client-signed `/end`. `/active` returns only
unexpired approved grants belonging to the authenticated host so the native host app can resume or end a
session after an app restart or a lost termination response. Pair revocation and session end clear the
grants and close the relay room. Pending requests expire after two minutes and host approval challenges
after 45 seconds. One host can have only one pending or approved session record at a time.

The relay accepts native peers only with a server-signed grant whose audience matches the `host` or
`viewer` role. Native sessions use isolated `session:<sessionID>` rooms, do not use browser bearer-link
tokens, and receive TURN credentials that expire no later than the grant. The relay closes the room at
grant expiry, pair revocation, or session end. Browser `hello` authentication remains on its existing path.
For the embedded Windows WebView2 only, the relay accepts the exact reserved `https://aerodesk-client.invalid`
Origin for the `viewer` role; the signed audience-bound session grant remains mandatory, `.invalid` cannot
resolve as a public website, and every other cross-origin session request is rejected. AD-033 includes the
macOS host approval screen and virtual keyboard/accessibility checks. AD-034 adds the macOS client request,
viewer sidecar, H.264 renderer, remote input and explicit text transfer. AD-035 adds the Windows WPF client
shell and WebView2 viewer over the same signed session API.

### AD-034 macOS paired-session viewer implementation

The existing macOS host app now has a separate **원격 연결** screen. It loads saved `PairedHost`
records, requests sessions through the client identity in Keychain, polls signed session status, verifies
the canonical server-signed `viewer` grant, and offers request cancellation and session termination.
The grant stays in memory and is handed to the `viewer` mode of `aerodesk-engine` only after signature,
audience, ID, nonce, and expiry checks pass.

The viewer sidecar joins the existing isolated relay session, waits for `peer-joined`, then creates a
recv-only H.264 WebRTC peer and the ordered `control` channel. The relay sends the peer-join identifier
to both native roles so a viewer that arrives before the host can wait without sending an early offer.
Incoming RTP single-NAL, STAP-A, and FU-A payloads are reassembled into bounded Annex-B frames. The
assembler checks RTP sequence continuity and timestamps, discarding damaged or incomplete access
units instead of joining them across packet loss. Timestamp deltas are widened before conversion to
microseconds. Frames are coalesced to one pending main-thread delivery before
`AVSampleBufferDisplayLayer`, so a slow UI does not accumulate an unbounded queue of frame data.
macOS captures pointer, drag, wheel, and supported physical keys in the viewer surface; focus loss
sends `release`. Text transfer is explicit: the viewer sends text only after a button action, and
received host text reaches the system pasteboard only after the user presses **클립보드에 복사**.
Both paths enforce the 8 KiB UTF-8 limit.

If the directory accepts a session request but its response is lost, the client retains the challenge's
session ID and polls signed status. A missing or expired session clears the uncertain request so the user
can retry or cancel without stranding a hidden pending session.
Before creating a challenge, the client also compares the directory pairing's host ID and public key
with the selected Keychain-backed `PairedHost`; a pairing that has changed identity is rejected before
it can create a session at an unexpected host.

Linux/Docker verification passed `go test -count=1 ./...`, `go test -race -count=1 ./...`,
`go vet ./...`, and a Windows/amd64 Go cross-build. The viewer sidecar also completed a loopback
approved-session test that exchanged a synthetic H.264 IDR frame and viewer control text. Hosted macOS
run [48452775110](https://github.com/zxcv859500/Aerodesk/actions/runs/48452775110) compiled the Swift
code and passed all 20 Core tests, but its headless window server exposed no SwiftUI accessibility button;
the viewer UI test then exited with signal 11, and the approval UI suite did not run. The workflow now
builds all Swift test targets and executes the Core suite without treating runtime UI checks as passed.
The final head [487d0b291e714c6e1c109c7cf75007a0456e3e12](https://github.com/zxcv859500/Aerodesk/commit/487d0b291e714c6e1c109c7cf75007a0456e3e12)
passed all jobs in [Actions run 48454090507](https://github.com/zxcv859500/Aerodesk/actions/runs/48454090507),
including the Apple Silicon app build and synthetic direct/TURN checks. PR [#89](https://github.com/zxcv859500/Aerodesk/pull/89)
was squash-merged as `4d8835d9fca6017c266474fd851af805ccbdf06d` and verified in `origin/main`.
Actual screen presentation, OS input/pasteboard permission behavior, accessible UI interaction, and
VoiceOver remain unverified.
The native client enables input only after the control DataChannel's open event, not the earlier
PeerConnection connected event, which can arrive before that channel is ready. The sidecar preserves
relay and malformed-pipe errors for the app; explicit parent cancellation and input-pipe EOF are clean exits.
The frame callback updates main-actor view state directly, preserving the bridge's single-pending-frame
bound instead of queueing another unbounded set of actor tasks.

### AD-035 Windows paired-session client implementation

The Windows client uses WPF for the paired-PC selector, status, request/cancel/end actions, explicit remote
input toggle, text send, host-text request, and user-triggered local clipboard copy. It calls the existing Go
client as a child process with structured JSON commands; Credential Manager identity, host ID/public-key
comparison, signed directory requests, status/grant validation, and cancellation stay in the Go client.
If a final request response is lost, the CLI returns the challenge session ID with an unknown outcome so the UI
polls or cancels that request instead of sending a duplicate.

The embedded WebView2 viewer page is shipped with the app and mapped to the reserved
`https://aerodesk-client.invalid` virtual origin. The relay has a narrow Origin exception for this exact viewer
origin; it does not weaken host or arbitrary cross-origin checks. The viewer grant is passed to JavaScript in
memory and the WebSocket uses the `session` role envelope. The viewer requests H.264, sends
allowlisted keyboard/pointer/wheel events only after the user enables input, and releases held input when the
window deactivates. Host text is displayed without changing the Windows clipboard; only the copy button calls
the Windows clipboard adapter. Both text directions enforce the 8 KiB UTF-8 limit.
The bounded control envelope is 64 KiB so JSON escaping cannot discard a valid maximum-size clipboard value.
Transient signaling/data-channel and ICE gathering timeouts, including initial connection failures, retry the same
approved session with bounded backoff. Closing during the initial request waits for its known/unknown outcome, then cancels the resulting
session; if cancellation fails, the window stays open so the user can retry.
The session status uses a WPF automation peer that explicitly exposes the polite live-region value because
the base TextBlock provider does not publish that UI Automation property. Text changes raise a
`LiveRegionChanged` event so screen readers are notified when the session state updates.
Both the app and UI-check runtime explicitly disable WPF's legacy accessibility compatibility switch so
the runtime provider exposes `LiveSetting` through UI Automation.
The hosted .NET 10.0.4 `AutomationElement` client schema does not include `LiveSettingProperty`, so the
Windows check reads the value from the WPF `IRawElementProviderSimple` and separately verifies the
`LiveRegionChanged` event. This does not verify Narrator announcements.

Local Go/API, JavaScript protocol, synthetic direct/TURN browser decode, Windows-target .NET build, and Windows
publish checks pass. The Windows UI Automation executable is configured for the Windows runner and is not counted
as passed until that job runs. Physical Windows input/clipboard behavior and Narrator usage remain separate
unverified checks; the local evidence is recorded in [docs/validation.md](validation.md#ad-035-windows-paired-session-client-로컬-가상-검증-2026-12-10).

### AD-030 macOS client identity 저장 단계

macOS 네이티브 client의 Ed25519 signing seed를 현재 macOS 사용자의 Keychain에
비동기화 항목으로 저장하는 adapter를 둡니다. Client `deviceID`는 directory API와 같은
`SHA-256(publicKey)` 소문자 hex 값으로 계산합니다. Adapter는 identity 생성·재조회·삭제와
signature 생성을 제공하며, room/token이나 relay bearer를 받거나 저장하지 않습니다.

macOS CI는 격리된 Keychain service 이름으로 생성 직후 저장소 재조회, 동일한 공개키/ID,
재조회한 identity의 Ed25519 서명 검증, 삭제 후 새 identity 생성을 검사합니다. 테스트는 앱
프로세스 자체를 재시작하지 않습니다. AD-032는 production Keychain adapter 소스를 포함한
격리 helper를 별도 프로세스로 두 번 실행해 저장소 재열기를 추가 검증합니다. AD-032의 CI·리뷰·병합 근거는
[`docs/validation.md`](validation.md#ad-032-macos-keychain-client-identity-프로세스-지속성-가상-검증-2026-12-08)에
기록했습니다. 이 단계는 persistent PC 목록,
pairing UI, host/server와의 실제 pairing, session transport, Windows Credential Manager/CNG,
Keychain backup/restore 및 하드웨어 격리를 검증하지 않습니다. PR #83의 macOS CI 검증 근거는
[`docs/validation.md`](validation.md#ad-030-macos-keychain-client-identity-가상-검증-2026-12-08)에
기록했습니다. AD-027은 계속 미완료입니다.

### AD-031 Windows client identity 저장 단계

Windows adapter는 현재 사용자 Credential Manager의 local-machine persistence generic
credential에 Ed25519 seed를 저장하며, seed로부터 공개키·directory 호환 `deviceID`를 다시
파생합니다. named mutex로 동시 첫 실행의 load/create/delete를 직렬화하고, bearer credential은
저장하지 않습니다. Windows CI에서 프로세스를 다시 실행해도 같은 키가 열리는지 검증합니다.
이 단계는 Windows UI, PC 목록·pairing, session transport, profile 이동·backup 또는 실제
장치 간 연결을 구현·검증하지 않습니다.

PR #84의 hosted Windows 검증에서 Credential Manager 저장·삭제, 새 프로세스에서의 재조회와
여섯 프로세스 동시 생성 일치를 검사했습니다. Linux·Windows·macOS 전체 Actions run과 리뷰,
병합 근거는 [`docs/validation.md`](validation.md#ad-031-windows-credential-manager-client-identity-가상-검증-2026-12-08)에
기록했습니다. 앱의 credential lifecycle 통합과 native pairing/session 흐름은 AD-027에 남습니다.

### 3. Signaling과 세션 수명주기

현재 `internal/relay`는 한 room에 host 하나와 viewer 하나만 두며, viewer가
offer를 보내면 host가 answer를 보내는 구조입니다. 이를 유지한 채 네이티브
앱을 붙이려면 최소한 다음 변경이 필요합니다.

- `role: viewer`와 브라우저 Origin을 전제로 하지 않는 명시적 native-client
  handshake 및 protocol version/capability 필드
- 장치 목록 조회·host presence·세션 요청/승인/거절/취소 API
- device ID와 client ID를 세션에 바인딩하고, 이전 세션의 offer/answer가 새
  세션에 섞이지 않도록 현재 `session` 격리를 확장
- 한 호스트의 동시 세션 정책. **한 세션만 허용한다는 정책 자체는 초기 native
  제품에서 재사용할 수 있지만**, 현재 room/token bearer·브라우저 역할/Origin·
  임시 viewer 인증 구현은 그대로 재사용할 수 없습니다. 두 번째 요청에는
  `busy`와 현재 세션 종료/대체 정책을 명시
- 연결 끊김·네트워크 전환·앱 종료를 `ended`로 확정하고 host의 입력 release를
  보장하는 상태 이벤트
- 서버에 저장되는 로그와 오류에서 room/token·세션 credential을 노출하지 않는
  정책 및 장치 취소 반영

기존 SDP, ICE 서버, H.264 RTP, `control` 데이터 채널은 위 signaling이 성공한
뒤 재사용할 수 있습니다. 단, native viewer가 현재 relay에 바로 연결된다는
뜻은 아닙니다. 먼저 위 인증·Origin·세션 계약을 구현하고 호환성 테스트를
추가해야 합니다.

## 플랫폼 앱 경계

### 네이티브 UI 접근성 계약

PC 선택, 세션 요청, host 승인, 취소·종료는 키보드만으로 탐색하고 실행할 수 있어야
합니다. 각 컨트롤은 의미 있는 이름과 역할을 OS 접근성 트리에 제공하고, 대기·연결·오류·
종료 상태 변경을 보조 기술에 알립니다. 앱은 OS의 시스템 글자 크기 설정을 따르고 큰 글자에서도
핵심 동작을 사용할 수 있어야 합니다. CI는 macOS 접근성 트리와 Windows UI Automation을 통해
이 계약을 검사합니다. VoiceOver와 Narrator의 실제 사용감은 각 플랫폼에서 별도로 확인합니다.

### 공통 코어

- 장치 디렉터리 API와 credential lifecycle
- signaling WebSocket/HTTPS client와 protocol version negotiation
- ICE/TURN 설정, PeerConnection, SDP, reconnect/backoff, session cancellation
- H.264 수신 프레임 및 control 메시지의 bounded parser
- 입력 이벤트의 공통 모델과 `release` 불변식
- 관측 이벤트: session ID, selected route, receive/decode/render timings

### Windows 앱

AD-035는 WPF native control surface와 WebView2 H.264/WebRTC surface를 사용합니다. Go CLI가
Windows Credential Manager identity와 signed session contract를 소유합니다. WebView2는 앱 안의
지역 파일을 예약된 `.invalid` virtual origin에 map하고, relay의 단일 viewer Origin 예외를 사용합니다.
보유 token을 주소·저장소에 노출하지 않습니다. Windows 클립보드 읽기·쓰기는 WPF UI가 명시적으로
관리합니다. Windows UI Automation 검사와 합성 WebRTC 검사는 CI에서 실행하며, 실제 Windows 입력·
클립보드 동작과 Narrator 사용감은 별도 확인입니다.

### macOS 앱

현재 SwiftUI host 앱의 **원격 연결** sidebar 화면에서 native client 흐름을 제공합니다.
ScreenCaptureKit과 `CGEvent`는 host 권한 경계이고, client는 CoreMedia H.264 rendering과
별도 로컬 입력 캡처 adapter를 사용합니다. host target의 캡처 검증을 통과했다고 client의
실제 렌더링·입력 동작까지 검증된 것으로 간주하지 않습니다. AD-034의 Mac 빌드·Swift 테스트와
실제 권한·VoiceOver 검증은 각기 별도 근거로 기록합니다.

### 브라우저 viewer

브라우저 viewer는 개발용·호환성용 fallback으로 유지할 수 있지만, 전용 네이티브
클라이언트의 완료 증거가 아닙니다. Chrome loopback·합성 H.264·브라우저 단위
테스트는 공통 전송 계약의 일부만 확인하며, 장치 목록에서 선택하는 native UI,
OS별 키 입력, 설치·업데이트·보안 저장소, Windows/macOS 간 실제 세션을 증명하지
않습니다.

## 구현 순서와 완료 기준

AD-025 이후의 구현 순서는 AD-027 pairing 기반 위에서 이어집니다.

1. AD-033에서 paired identity에 바인딩된 세션 요청·host 승인·취소·만료 API와
   relay authorization을 구현하고 browser bearer-link 경계가 유지되는지 검증합니다.
2. AD-034와 AD-035에서 각각 macOS·Windows native client의 세션 화면과 전송 adapter를
   연결합니다. 합성 direct/TURN, reconnect, release, malformed-message 검증을 포함합니다.
3. AD-036은 세션 전송 이후 여러 화면의 track·좌표 계약을 추가하고, AD-037은 단방향
   호스트 시스템 오디오를 합성 PCM으로 검증합니다. 각각 별도 feature PR을 사용합니다.
4. 실제 호스트 Mac, Windows/macOS client, 외부망에서 권한·입력·영상·재접속·오디오를
   확인하고 RDP 비교 기준을 별도 기록합니다. 이 단계는 가상 검증으로 대체하지 않습니다.

이 문서의 완료는 **아키텍처 조사와 경계 확정**만 의미합니다. 네이티브 앱이
구현됐거나 RDP와 동등하다는 의미가 아니며, 그 판단은 후속 작업의 완료 기준으로
남깁니다.
