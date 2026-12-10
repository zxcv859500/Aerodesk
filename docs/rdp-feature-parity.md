# Windows RDP 기능 동등성 기준

이 문서는 AeroDesk의 기능 범위를 Windows RDP와 비교하기 위한 기준 목록이다.
기능 이름이 비슷하다는 이유로 동등하다고 판정하지 않는다. 각 항목은 `지원`,
`부분 지원`, `미지원`, `범위 결정 필요`, `외부 검증 필요` 중 하나로 상태를
기록하고, 구현과 실제 환경 검증을 분리한다.

RDP의 동작은 Windows 버전, 호스트 정책, 클라이언트, RD Gateway와 리디렉션
정책에 따라 달라질 수 있다. 따라서 아래의 RDP 열은 제품의 가능한 기능 범위이며,
특정 상용 클라이언트의 모든 옵션을 보장한다는 뜻이 아니다.

## 비교 기준

| 영역 | RDP 기능 범위 | AeroDesk 현재 상태 | 최종 판정 조건 | 작업 ID |
| --- | --- | --- | --- | --- |
| 화면 캡처·그래픽 | 원격 그래픽 명령/코덱, H.264 AVC444 등 구성별 그래픽 경로 | ScreenCaptureKit 기반 화면 영상, H.264 4:2:0 단일 트랙 | 같은 장면에서 글자 가독성·지연·대역폭·프레임률 측정 | AD-005, AD-018 |
| 해상도·배율 | 창 크기 협상, 동적 해상도, 다중 모니터·모니터별 배율 | 뷰어 크기에 따라 세션 중 캡처/H.264 출력 크기를 조정; 현재 한 디스플레이만 사용하고 macOS 디스플레이 모드는 유지 | 합성 direct/TURN 전환 E2E 통과; AD-001 Mac에서 실제 ScreenCaptureKit·하드웨어 인코더·배율 변경 검증 필요; 동시 다중 디스플레이는 AD-036 구현·가상 시험 뒤 실제 화면 확인 필요 | AD-001, AD-016, AD-029, AD-036 |
| 포인터·키보드 | Windows 키, 키보드 배열, IME, 마우스·터치·펜 입력 | Host는 macOS CGEvent를 사용하고 AD-034 native viewer는 포인터·드래그·휠·지원 물리 키를 relay로 전달하며 포커스 해제 때 `release` 전송 | 한/영 IME, 배열, 조합키, 포커스 이탈과 실제 입력 주입은 Mac에서 확인; Windows client는 AD-035에서 구현 | AD-002, AD-034, AD-035 |
| 클립보드 | 양방향 텍스트/이미지 등 정책별 클립보드 리디렉션 | 브라우저와 AD-034 native viewer에서 명시적 양방향 텍스트 동작, UTF-8 8 KiB 제한; 자동 동기화·이미지 미지원 | API/protocol 한계는 가상 시험; 실제 pasteboard 권한·OS 연동은 Mac 확인, Windows client는 AD-035 | AD-020, AD-034, AD-035 |
| 오디오 | 원격 오디오 재생/녹음, 정책별 장치 리디렉션 | 단방향 host 시스템 오디오를 Opus RTP로 전송; remote microphone·recording·전체 장치 리디렉션은 미지원 | 합성 PCM direct/TURN, mute·재연결·WebRTC A/V stream 동기화 통과; macOS 캡처 권한·실제 출력 장치·지연과 native 재생 미검증 | AD-037 |
| 파일·드라이브 | 드라이브/폴더, 파일 복사, 프린터·장치 리디렉션 | 미지원; v1에서 제외 | 요구사항·위협 모델·사용자 동의·전송 제한이 별도 승인되기 전 구현하지 않음 | AD-012 |
| 전송 경로 | RD Gateway TCP 443, UDP/Shortpath, 다중 전송·경로 전환 | WSS 중개, TURN UDP/TCP 3478, 선택적 TURN/TLS | 공인 서버와 제한망에서 ICE 경로·재접속·인증서 갱신 측정 | AD-003, AD-004, AD-009 |
| 보안·인증 | 계정·정책·NLA·인증서·MFA 등 배포별 인증 | 브라우저 bearer session link 경로를 유지하고, native paired session은 서버 서명·audience별 권한, 매 세션 host 승인, revoke/end/expiry relay 종료를 추가; AD-034 Mac viewer는 signed viewer grant를 검증해 연결 | API·direct/TURN·loopback native viewer 합성 경로를 가상 검증하고 Mac UI/외부망은 별도 확인. RDP 계정/NLA/MFA 동등성은 주장하지 않음 | AD-011, AD-027, AD-033, AD-034, AD-035 |
| 세션·복구 | 세션 유지, 재연결, 세션 호스트 관리 | 새 WebRTC 협상 기반 제한적 재접속 | 네트워크 전환·서버 재시작·TURN 만료·12시간 장기 시험 | AD-006, AD-015 |
| 관리·감사 | 사용자/세션 정책, 이벤트·감사, 중앙 관리 | v1은 중앙 계정·역할·정책·감사 없이 단일 호스트 공유와 운영 로그만 제공 | 대상 조직·배포 방식·관리자 역할·로그 보존/개인정보 요구가 생기면 별도 범위 결정; 운영 로그를 감사 기능으로 판정하지 않음 | AD-017 |
| 접근성 | Windows 접근성·단축키·입력 보조와 클라이언트 통합 | AD-033 host 승인과 AD-034 Mac viewer에 접근성 XCTest를 두고, hosted macOS CI에서 Swift test target을 컴파일 | headless CI에서는 SwiftUI 접근성 트리가 제공되지 않아 UI XCTest 실행을 확인하지 못함; VoiceOver/Narrator 실제 사용감과 Windows client UI도 미검증 | AD-002, AD-033, AD-034, AD-035 |
| 배포·운영 | 서명, 정책 배포, Gateway/인증서 운영 | Docker/Compose, ad hoc macOS 앱, 선택적 TURN/TLS | 공인 서버·공증·인증서 갱신·복구 절차 실증 | AD-003, AD-008, AD-009 |

## 상태 판정 규칙

- `지원`: 코드가 해당 범위를 구현하고 자동 검증이 통과했으며, 필요한 외부 환경
  검증도 완료된 경우에만 사용한다.
- `부분 지원`: 일부 경로만 구현했거나 RDP의 기능 범위보다 제한적인 경우다.
- `미지원`: 현재 코드에 기능이 없으며 별도 작업이 필요하다.
- `범위 결정 필요`: 제품 요구사항이나 보안 정책이 정해지지 않아 구현하지 않는다.
- `외부 검증 필요`: 코드와 자동 검증은 가능하지만 Mac, Windows, 인터넷망, 공증
  등 이 환경 밖의 증거가 필요한 경우다.

## 명시적인 비동등성

이 문서의 모든 항목을 완료해도 AeroDesk가 Windows RDP와 프로토콜·기능·성능상
완전히 동일해지는 것은 아니다. RDP의 Windows 세션 통합, 기업형 정책, 가상 채널,
장치 리디렉션과 Windows 전용 동작은 별도 제품 범위로 남을 수 있다. 최종 보고서는
기능별 상태와 측정 결과를 사용하고, 전체적인 "RDP와 동일" 주장을 하지 않는다.

## 출처

- [Microsoft RDP overview](https://learn.microsoft.com/en-us/windows/desktop/termserv/remote-desktop-protocol)
- [Remote Desktop client feature comparison](https://learn.microsoft.com/en-us/windows-server/remote/remote-desktop-services/clients/remote-desktop-features)
- [RDS ports and RD Gateway](https://learn.microsoft.com/en-us/troubleshoot/windows-server/remote/ports-used-by-rds)
- [RDP Shortpath](https://learn.microsoft.com/en-us/azure/virtual-desktop/rdp-shortpath)
- [RDP multitransport](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-rdpemt/4d98f550-6b0d-4d5f-89f5-2ac8616246a2)
