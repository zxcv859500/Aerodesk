# Windows RDP 대비 기능 격차

이 문서는 현재 AeroDesk 소스와 Microsoft의 공개 RDP 자료를 비교한 설계·작업
분석입니다. RDP가 제공하는 기능은 배포 제품·클라이언트·정책에 따라 달라질 수
있으므로, 이 문서는 AeroDesk가 RDP와 동등하다고 주장하는 측정 결과가 아닙니다.
성능 판정은 [검증 계획](validation.md#성능-비교)과 AD-005에서 별도로 합니다.

## 비교표

| 영역 | RDP에서 확인되는 범위 | AeroDesk 현재 상태 | 사용자 영향 | 작업/검증 |
| --- | --- | --- | --- | --- |
| 그래픽·텍스트 | 원격 그래픽 전송과 가상 채널 확장, 구성에 따른 H.264 그래픽 코덱 | H.264 4:2:0, 최대 1920×1080·60fps, 단일 비디오 트랙 | 작은 글자·색 텍스트와 정적 화면에서 RDP AVC444보다 불리할 수 있음 | AD-005 측정, AD-019 코덱·품질 전략 |
| 해상도·모니터 | 다중 모니터, 사용자 지정·동적 해상도와 배율 지원 | 뷰어 크기 요청에 맞춰 캡처/H.264 출력 크기를 세션 중 조정; 한 디스플레이만 공유하고 macOS 표시 모드는 유지 | 합성 direct/TURN 전환은 통과; 실제 Mac 캡처·인코더·Retina/외장 화면은 AD-001에서 확인; 다중 모니터는 AD-012 우선순위 결정 전까지 미확정 | AD-001, AD-012, AD-016, AD-029 |
| 입력·키보드 | 키보드 후킹과 특수 Windows 키 조합 전달 | 브라우저 물리 키 코드 화이트리스트; 브라우저 예약 키와 IME는 제한 | 한글 IME, 배열 차이, 예약 단축키가 RDP보다 불완전할 수 있음 | AD-002와 실제 클라이언트 검증 |
| 클립보드·오디오·장치 | 클립보드, 오디오, 드라이브/폴더, 프린터·장치 리디렉션을 정책별 제공 | 오디오·클립보드·파일 전송·장치 리디렉션 없음 | 원격 작업 공간으로서의 통합성이 낮음 | 기존 AD-012의 범위 결정 후 분할 |
| 네트워크 경로 | RD Gateway의 TCP 443, UDP 전송/Shortpath 및 일부 제품의 다중 경로 | HTTPS/WSS 중개와 TURN UDP/TCP 3478; TURN/TLS 443·다중 경로 없음 | 제한망·UDP 손실·경로 전환에서 연결성이 낮을 수 있음 | 기존 AD-009, AD-004 외부망 검증 |
| 세션 연속성 | 게이트웨이·세션 호스트 기반 재연결과 세션 유지 시나리오 | 연결 실패 시 새 WebRTC 협상; TURN 자격 증명은 12시간 후 재접속 필요 | 네트워크 전환·서버 재시작 후 세션 복구가 약함 | AD-015, AD-006 장시간 검증 |
| 인증·세션 모델 | RDS 계정, 정책, 스마트카드/WebAuthn 등 배포별 인증·권한 | 현재 공유 링크 bearer token, 호스트 등록 키, 로그인된 macOS 사용자 한 명; native v1의 host-approved device pairing은 설계만 결정됨 | 링크 탈취·운영자 신뢰 경계가 RDP 기업 배포보다 단순함 | AD-011 범위 결정 완료; AD-027 구현 및 보안 검토 |
| 관리·확장 | 정적/동적 가상 채널로 리디렉션과 관리 기능 확장 | 영상·입력 데이터 채널 중심, 계정·정책·감사 기능 없음 | 기업 운영·감사·기능 확장성이 낮음 | AD-017 범위 결정 |

## 확인된 결론과 미확정 추론

- AeroDesk의 가장 명확한 기능 격차는 리디렉션·다중 모니터·동적 해상도·기업형
  인증/관리입니다. 이들은 단순한 지연 최적화로 해결되지 않습니다.
- RDP가 TCP 443와 UDP 경로를 제공한다는 사실만으로 AeroDesk의 인터넷 연결이
  열악하다고 단정할 수 없습니다. 실제 NAT·방화벽·손실 조건에서 AD-004/AD-009를
  측정해야 합니다.
- H.264 4:2:0이 RDP보다 느리거나 빠르다는 결론도 낼 수 없습니다. 동일 화질·망·호스트
  조건의 AD-005 측정 전에는 코덱 교체를 성능 해결책으로 확정하지 않습니다.
- 커널 드라이버나 별도 로그인 세션은 현재 AeroDesk 범위 밖이며, RDP 기능 목록에
  있다는 이유만으로 도입하지 않습니다.

## 출처

- [Microsoft RDP overview and features](https://learn.microsoft.com/en-us/windows/desktop/termserv/remote-desktop-protocol)
- [Compare Remote Desktop client features](https://learn.microsoft.com/en-us/windows-server/remote/remote-desktop-services/clients/remote-desktop-features)
- [Remote Desktop ports and RD Gateway](https://learn.microsoft.com/en-us/troubleshoot/windows-server/remote/ports-used-by-rds)
- [RDP Shortpath](https://learn.microsoft.com/en-us/azure/virtual-desktop/rdp-shortpath)
- [RDP channels and multitransport](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-rdpemt/4d98f550-6b0d-4d5f-89f5-2ac8616246a2)
