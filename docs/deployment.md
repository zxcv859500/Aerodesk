# 인터넷 배포

Mac과 접속 브라우저가 모두 외부 서버에 연결합니다. 외부 연결을 중개하는 HTTPS/WSS
서버와 NAT/방화벽 때문에 직접 연결이 안 될 때 사용하는 TURN 서버를 함께 배포합니다.
이 안내는 **사용자가 관리하는 공인 IPv4 Linux VPS 한 대**를 대상으로 합니다.
제공된 구성은 아직 사용자의 서버에 배포된 상태가 아닙니다.

## 준비

- Linux VPS에 Docker Engine과 Docker Compose v2 설치.
- 예: `desk.example.com` DNS A 레코드를 VPS 공인 IPv4로 설정.
- DNS 프록시/CDN을 사용한다면 직접 DNS 모드로 설정. 일반 HTTP 프록시는 TURN을 전달하지 않습니다.
- VPS 방화벽과 클라우드 보안 그룹에서 다음 인바운드를 허용.

| 포트 | 프로토콜 | 용도 |
| --- | --- | --- |
| 80 | TCP | HTTPS 인증서 발급/갱신과 HTTPS 리다이렉트 |
| 443 | TCP | 브라우저와 Mac의 HTTPS/WSS |
| 3478 | UDP, TCP | STUN/TURN 클라이언트 연결 |
| 5349 | TCP | 선택적 TURN/TLS 기본 포트 |
| 49160–49200 | UDP | coturn 미디어 릴레이 할당 |

3000번 포트는 인터넷에 열지 않습니다. 서버 내부 루프백에만 게시됩니다.
Linux `network_mode: host`를 사용하므로 이 Compose 파일을 macOS Docker Desktop용
네트워크 예제로 사용하지 마세요. 다른 프로그램이 80/443/3478 포트를 점유한다면
배포 전에 포트 또는 기존 프록시 구성을 조정해야 합니다.

## 설정과 실행

서버에서 저장소를 받은 후 설정합니다.

```sh
git clone https://github.com/zxcv859500/Aerodesk.git
cd Aerodesk
cp deploy/.env.example deploy/.env
chmod 600 deploy/.env
openssl rand -hex 32
openssl rand -hex 32
```

두 난수 출력은 서로 다른 비밀 값입니다. `deploy/.env`에 다음 값을 입력합니다.
이 파일은 Git에서 제외됩니다. 출력한 비밀을 이슈, 스크린샷, 지원 요청에 넣지 마세요.

| 변수 | 값 |
| --- | --- |
| `AERODESK_DOMAIN` | `desk.example.com`처럼 실제 DNS 이름 |
| `AERODESK_PUBLIC_IP` | VPS 공인 IPv4 |
| `AERODESK_TURN_RELAY_IP` | VPS 인터페이스에 실제 할당된 IPv4. 1:1 NAT 환경이면 사설 IP |
| `AERODESK_TURN_LISTEN_IP` | coturn client listener bind IPv4. 운영 기본값은 `0.0.0.0`, 로컬 가상 검증은 `127.0.0.1` |
| `AERODESK_HOST_KEY` | 첫 번째 64자리 hex 난수. Mac 앱에도 입력 |
| `AERODESK_TURN_SECRET` | 두 번째 64자리 hex 난수. 서버끼리만 공유 |
| `AERODESK_TURN_CREDENTIAL_TTL` | TURN REST 자격 증명 수명. 기본 `12h`, `1m`–`24h` 범위 |
| `AERODESK_TURN_TLS_PORT` | 선택적 TURN/TLS 수신 포트. 기본 5349 |
| `AERODESK_TURN_TLS_CERT` / `AERODESK_TURN_TLS_KEY` | 컨테이너에 마운트한 인증서·개인키 경로. 둘 다 설정해야 활성화 |

```sh
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
docker compose --env-file deploy/.env -f deploy/docker-compose.yml ps
docker compose --env-file deploy/.env -f deploy/docker-compose.yml logs --tail=80
```

Caddy는 실제 DNS 이름과 외부 도달 가능성이 올바를 때 HTTPS 인증서를 자동으로
발급·갱신합니다. `https://실제도메인/`에서 접속 화면이 열리는지 확인합니다.
Mac 앱에 같은 HTTPS 주소와 호스트 등록 키를 입력한 후 공유를 시작합니다.

Compose는 relay의 `/var/lib/aerodesk/directory.json`을 named volume `relay_data`에
저장합니다. 현재 파일에는 native host/client 공개키와 pairing 상태·presence만 기록하며,
OS 개인키나 브라우저 session bearer는 저장하지 않습니다. 이 디렉터리 API는 아직 native
앱에 연결되지 않아 현재 웹/호스트 UI에서 pairing을 시작할 수 없습니다. `docker compose down`
은 volume을 보존하지만 `down -v`는 등록된 pair 목록을 삭제합니다. 이 JSON 저장소는 단일
relay 프로세스 전용이고, 여러 replica를 띄우기 전에 공유 트랜잭션 저장소로 교체해야 합니다.

`docker compose config`는 비밀 값을 펼쳐 출력할 수 있으므로 로그/채팅에 붙이지
마세요. 설정 문법만 확인하려면 같은 `--env-file`·`-f` 옵션으로 `config --quiet`를
사용합니다. Docker 접근 권한이 있는 서버 관리자는 컨테이너 환경 변수도 읽을 수
있습니다. 이 예제는 Docker 관리자와 VPS 운영자를 신뢰합니다.

## 연결 경로 확인

첫 시험은 같은 LAN에서 하고, 다음 시험은 노트북을 휴대전화 테더링 등 다른
네트워크에 연결해 진행합니다. 연결됐다는 사실만으로 TURN 경유가 검증되지는 않습니다.
브라우저 WebRTC 통계의 선택된 candidate pair와 로컬/원격 candidate type을 확인해
`host`/`srflx` 직접 경로와 `relay` 경로를 구별하세요. Chrome/Edge의
`chrome://webrtc-internals` 또는 `edge://webrtc-internals`에서도 확인할 수 있습니다.
클라이언트의 TURN만 사용 옵션을 연결 전에 켜면 직접 연결을 사용하지 않는
경유 시험을 할 수 있습니다. 연결 후 실제 candidate type도 함께 확인하세요.

TURN 자격 증명은 인증 후 발급되며 coturn의 REST 인증용 HMAC 공유 비밀과 일치해야
합니다. 서버 시간이 어긋나면 만료 검증이 실패하므로 VPS의 시간 동기화를 유지합니다.
기본 TURN 자격 증명 유효기간은 발급 후 12시간입니다. 장시간 접속에서는 만료 전에
재접속해 갱신해야 하며, 무중단으로 자격 증명을 바꾸는 기능은 구현하지 않았습니다.
외부 IP/인터페이스 IP 오류와 UDP 릴레이 포트 누락은 "웹페이지는 열리지만 영상은
연결되지 않는" 흔한 원인입니다.

## TCP와 TLS의 차이

기본 예제는 `turn:도메인:3478?transport=udp`와
`turn:도메인:3478?transport=tcp`를 제공합니다. TURN/TCP는 브라우저↔TURN 구간을
TCP로 전송하며, 릴레이↔상대 peer 구간은 WebRTC에 필요한 UDP 할당을 사용합니다.
coturn의 `no-tcp-relay`는 RFC 6062 TCP 릴레이 할당을 끄는 옵션이며 이 TURN/TCP
연결을 끄는 옵션이 아닙니다. 영상·입력 자체의 WebRTC 암호화는 유지됩니다.

**443만 허용하는 사내망까지 지원하는 구성은 기본 예제에 포함하지 않습니다.**
그 환경에는 유효한 서버 인증서를 갖춘 `turns:turn.example.com:443?transport=tcp`
서버가 추가로 필요합니다. Caddy의 일반 HTTP reverse proxy는 TURN을 프록시하지
않으며, 같은 IP의 443을 동시에 차지할 수 없습니다. 별도 공인 IP/서버에 TURN/TLS를
배포하거나 적절한 L4 분기를 구성하고 `AERODESK_TURN_URLS`에 `turns:` URL을
추가하세요. 선택적 설정은 `deploy/turn-certs`를 `/etc/coturn/certs`에 마운트하고
`AERODESK_TURN_TLS_CERT`, `AERODESK_TURN_TLS_KEY`를 설정하는 방식입니다.
Compose는 검증된 `coturn/coturn:4.19.2-r0` manifest digest를 고정해 사용합니다. 이미지는
`nobody`(UID/GID 65534)로 실행됩니다. 마운트한
개인키는 이 사용자만 읽을 수 있도록 소유자·그룹과 권한을 맞추고, world-readable 권한은
사용하지 마세요.

Cloud/Linux 로컬 검증은 `./scripts/test-turn-tls.sh`로 실행합니다. 임시 자체 서명 인증서를
사용해 외부 경로가 차단된 Docker 내부 네트워크에서 별도 클라이언트 컨테이너가 coturn에
접속합니다. TLS 인증서와 호스트 이름, TURN REST HMAC 할당, 만료 자격 증명 거부,
예약된 TEST-NET-1 IPv4 peer permission을 기본 5349와 선택적 443 포트에서 확인합니다.
이 가상 시험은 공인 인증서·외부 TCP 443 도달성·L4 분기·실제 제한망 정책·인증서 갱신을
검증하지 않습니다. 운영 인증서 배포·갱신과 실제 제한망 시험은 별도로 남습니다.

전체 Compose 구성을 loopback 전용으로 시험하려면 `./scripts/test-deployment-e2e.sh`를 실행합니다.
이 검사는 임시 `localhost` 도메인과 Caddy 내부 CA로 HTTPS/WSS, host-key 인증, relay가 발급한
TURN REST 자격 증명, coturn 할당을 확인하고 임시 Compose 볼륨을 정리합니다. VPS 공인 DNS·인증서,
외부 reachability, 실제 방화벽/NAT와 공인 인터페이스는 검증하지 않습니다.

## 운영과 중단

- 호스트 등록 키 유출: 새 난수로 변경하고 relay 재시작, 모든 Mac 앱 설정 갱신.
- 접속 링크 유출: Mac에서 공유 중지 후 재시작. 새 room/token 발급.
- TURN 공유 비밀 변경: relay와 coturn을 함께 갱신. 기존 연결은 재접속이 필요할 수 있음.
- 영구 접속 링크/무인 접속은 없음. 앱 종료 또는 서버 재시작 시 다시 연결해야 함.
- 기본 coturn 동시 할당/대역폭 한도는 소규모 시험용. 실제 사용량과 VPS 전송 비용 관찰.
- 업그레이드는 변경 사항 검토 후 `up -d --build`. 서비스 중단은 `down`.

```sh
docker compose --env-file deploy/.env -f deploy/docker-compose.yml down
```

`down`은 기본적으로 Caddy 인증서 볼륨을 삭제하지 않습니다. 인증서 갱신에 필요한
상태를 보존하세요. 운영 배포에서는 이미지 digest 고정, 백업, 취약점 업데이트,
접근 정책, 이용자별 인증과 모니터링을 별도로 정해야 합니다.

공식 자료: [Caddy 자동 HTTPS](https://caddyserver.com/docs/automatic-https),
[Caddy reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy),
[coturn 설정 예제](https://github.com/coturn/coturn/blob/master/examples/etc/turnserver.conf),
[coturn REST 인증](https://github.com/coturn/coturn/blob/master/README.turnserver).
