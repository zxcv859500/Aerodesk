# AeroDesk 설치 안내

이 안내는 Windows x64와 Apple Silicon Mac용 미리보기 패키지에 적용됩니다. 현재 패키지는 서명되지 않았습니다. macOS Gatekeeper와 Windows SmartScreen이 실행을 막을 수 있으므로 일반 배포용으로 사용하지 않습니다. 정식 서명·공증은 [AD-008](../TODO.md)에 남아 있습니다.

## 설치 파일 받기

1. GitHub 저장소의 **Actions → Build and test**를 엽니다.
2. **Run workflow**를 눌러 `main` 브랜치에서 실행합니다.
3. Linux, Windows, macOS 작업이 모두 성공한 실행을 엽니다.
4. 사용하는 OS의 `AeroDesk-…-installer` artifact를 내려받아 압축을 풉니다. Artifact는 하루 동안 보관됩니다.

## Windows 10/11 x64

1. `AeroDesk-Setup-windows-x64.exe`를 실행합니다. 관리자 권한은 필요하지 않습니다.
2. 설치가 끝나면 시작 메뉴에서 **AeroDesk**를 엽니다.
3. 설치 프로그램은 Microsoft Edge WebView2 Runtime을 확인하고, 없을 때만 Microsoft bootstrapper를 실행합니다. Runtime이 없는 PC에 처음 설치할 때는 인터넷 연결이 필요합니다. 설치 중 재시작을 요청하면 재시작한 뒤 AeroDesk를 엽니다.
4. 새 PC를 등록하려면 설치 폴더의 `aerodesk-client.exe`로 페어링 코드를 입력합니다. PowerShell에서 다음을 실행하고 서버 주소와 이름을 바꿔 입력한 뒤, 프롬프트에 1회 코드를 붙여 넣습니다.

   ```powershell
   & "$env:LOCALAPPDATA\Programs\AeroDesk\aerodesk-client.exe" pair --directory https://<server>/api/directory --name "My Mac"
   ```

   등록한 PC가 AeroDesk 창의 목록에 나타납니다.

## Apple Silicon Mac

1. `AeroDesk-macos-arm64.dmg`를 열고 `AeroDesk.app`을 **Applications** 폴더로 끌어 놓습니다.
2. 디스크 이미지를 추출하고 Applications에서 AeroDesk를 엽니다.
3. 화면 공유를 시작할 때 macOS가 요청하면 **Screen & System Audio Recording**과 **Accessibility** 권한을 허용합니다. 권한을 바꾼 뒤 앱을 다시 열어야 할 수 있습니다.
4. **기기** 화면에서 페어링 코드를 만들거나 입력해 PC를 등록합니다.

## 업데이트와 제거

- Windows 업데이트: AeroDesk를 닫고 새 설치 프로그램을 실행합니다. 기존 설치 경로를 사용해 앱 파일만 갱신합니다.
- Mac 업데이트: AeroDesk를 닫고 새 DMG의 앱을 Applications로 복사해 기존 앱을 대체합니다.
- Windows 제거: **설정 → 앱 → 설치된 앱 → AeroDesk → 제거**를 선택합니다.
- Mac 제거: Applications에서 AeroDesk를 휴지통으로 옮깁니다.

앱 제거는 실행 파일만 삭제합니다. 페어링 목록과 기기 키는 별도로 보관되며 업데이트·제거 과정에서 지우지 않습니다. Windows 페어링 목록은 `%APPDATA%\AeroDesk\paired-devices.json`, 개인키는 Windows Credential Manager에 있습니다. Mac 목록은 `~/Library/Application Support/AeroDesk/paired-devices-v1.json`, 개인키는 Keychain에 있습니다. 이 데이터를 직접 삭제하면 저장된 PC 등록이나 이 기기의 identity가 사라집니다.
