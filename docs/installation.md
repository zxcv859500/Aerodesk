# AeroDesk 설치 안내

이 안내는 Windows x64와 Apple Silicon Mac용 미리보기 패키지에 적용됩니다. 현재 패키지는 서명되지 않았습니다. macOS Gatekeeper와 Windows SmartScreen이 실행을 막을 수 있으므로 일반 배포용으로 사용하지 않습니다. 정식 서명·공증은 [AD-008](../TODO.md)에 남아 있습니다.

## 설치 파일 받기

1. [GitHub Releases](https://github.com/zxcv859500/Aerodesk/releases)를 엽니다.
2. 최신 `vMAJOR.MINOR.PATCH` preview 항목에서 운영체제에 맞는 설치 파일과 `SHA256SUMS`를 내려받습니다.
3. Releases에 preview가 없으면 아직 사용자용 버전 설치 파일이 공개되지 않은 상태입니다. Actions artifact는 개발 검증용이며 하루 뒤 만료됩니다.

버전 태그 빌드는 Linux·Windows·macOS 검증을 모두 통과한 뒤에만 서명되지 않은 preview Release를 만들고,
Windows x64 설치 파일과 Apple Silicon Mac DMG 및 SHA-256 체크섬을 첨부합니다.

## Windows 10/11 x64

1. `AeroDesk-Setup-windows-x64.exe`를 실행합니다. 관리자 권한은 필요하지 않습니다.
2. 설치가 끝나면 시작 메뉴에서 **AeroDesk**를 엽니다.
3. 설치 프로그램은 Microsoft Edge WebView2 Runtime을 확인하고, 없을 때만 Microsoft bootstrapper를 실행합니다. Runtime이 없는 PC에 처음 설치할 때는 인터넷 연결이 필요합니다. 설치 중 재시작을 요청하면 재시작한 뒤 AeroDesk를 엽니다.
4. AeroDesk에서 **PC 추가**를 누르고 호스트의 디렉터리 주소, PC 이름, 1회 코드를 입력합니다. 호스트가 등록을 승인하면 목록에서 연결할 수 있습니다. 코드는 저장하지 않습니다.

## Apple Silicon Mac

1. `AeroDesk-macos-arm64.dmg`를 열고 `AeroDesk.app`을 **Applications** 폴더로 끌어 놓습니다.
2. 디스크 이미지를 추출하고 Applications에서 AeroDesk를 엽니다.
3. 화면 공유를 시작할 때 macOS가 요청하면 **Screen & System Audio Recording**과 **Accessibility** 권한을 허용합니다. 권한을 바꾼 뒤 앱을 다시 열어야 할 수 있습니다.
4. **기기** 화면에서 페어링 코드를 만들거나 입력해 PC를 등록합니다. 호스트가 요청을 승인하면 기기 목록에 나타납니다.

## 업데이트와 제거

- Windows 업데이트: AeroDesk를 닫고 새 설치 프로그램을 실행합니다. 기존 설치 경로를 사용해 앱 파일만 갱신합니다.
- Mac 업데이트: AeroDesk를 닫고 새 DMG의 앱을 Applications로 복사해 기존 앱을 대체합니다.
- Windows 제거: **설정 → 앱 → 설치된 앱 → AeroDesk → 제거**를 선택합니다.
- Mac 제거: Applications에서 AeroDesk를 휴지통으로 옮깁니다.

다운로드한 파일의 SHA-256을 확인하려면 Windows PowerShell에서 `Get-FileHash <파일 경로> -Algorithm SHA256`,
macOS에서 `shasum -a 256 <파일 경로>`를 실행해 `SHA256SUMS` 값과 비교합니다.

앱 제거는 실행 파일만 삭제합니다. 페어링 목록과 기기 키는 별도로 보관되며 업데이트·제거 과정에서 지우지 않습니다. Windows 페어링 목록은 `%APPDATA%\AeroDesk\paired-devices.json`, 개인키는 Windows Credential Manager에 있습니다. Mac 목록은 `~/Library/Application Support/AeroDesk/paired-devices-v1.json`, 개인키는 Keychain에 있습니다. 이 데이터를 직접 삭제하면 저장된 PC 등록이나 이 기기의 identity가 사라집니다.
