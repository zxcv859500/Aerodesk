# 정식 배포 파일 서명

`.github/workflows/signed-distribution.yml`은 요청했을 때 macOS와 Windows 설치 파일을 서명하는 수동
워크플로입니다. `main`에서 실행하고, `vMAJOR.MINOR.PATCH` 형식 tag가 `main`에 포함되어 있어야 합니다.
빌드 job은 서명 비밀 값에 접근하지 않습니다. macOS와 Windows 서명 job만
`distribution-signing` Environment의 비밀 값을 사용합니다.

`validate-source`는 선택한 tag를 commit SHA로 해석하고 그 commit이 `main`에 포함되는지 확인합니다. macOS·Windows
build job과 sign job은 모두 해당 SHA를 checkout하므로, signing artifact를 만드는 빌드와 설치 lifecycle 검증 스크립트가
같은 tagged source를 사용합니다. GitHub Actions workflow 정의 자체는 `main`에서 실행됩니다.

## GitHub 설정

저장소 **Settings → Environments**에서 `distribution-signing` Environment를 만들고 다음 비밀 값을
추가합니다. 인증서 파일은 개인 키를 포함한 PKCS#12/PFX여야 합니다. base64 인코딩된 값만 GitHub
Environment Secrets에 저장하고 원본 인증서·API key를 저장소에 올리지 않습니다.

로컬에서 파일을 base64로 바꿉니다. 출력 전체를 GitHub Environment Secret에 직접 붙여 넣고, 채팅·이슈·저장소 파일에는
복사하지 않습니다.

```sh
base64 -i DeveloperID.p12 | tr -d '\n'
base64 -i AuthKey_XXXXXXXXXX.p8 | tr -d '\n'
```

Windows PowerShell에서는 다음으로 PFX를 인코딩합니다.

```powershell
[Convert]::ToBase64String([IO.File]::ReadAllBytes('C:\path\to\codesigning.pfx'))
```

| Secret | 내용 |
| --- | --- |
| `MACOS_DEVELOPER_ID_P12_BASE64` | Developer ID Application 인증서와 개인 키가 든 `.p12`의 base64 |
| `MACOS_DEVELOPER_ID_P12_PASSWORD` | `.p12` 내보내기 암호 |
| `MACOS_NOTARY_API_KEY_P8_BASE64` | App Store Connect API `.p8` 파일의 base64 |
| `MACOS_NOTARY_KEY_ID` | App Store Connect API key ID |
| `MACOS_NOTARY_ISSUER_ID` | App Store Connect issuer ID |
| `WINDOWS_AUTHENTICODE_PFX_BASE64` | Authenticode 코드 서명 인증서와 개인 키가 든 `.pfx`의 base64 |
| `WINDOWS_AUTHENTICODE_PFX_PASSWORD` | `.pfx` 내보내기 암호 |

Environment access를 필요한 저장소 관리자에게만 허용하고, 조직 정책이 요구하면 보호 reviewer를 설정합니다.
서명 job은 인증서와 API key를 실행 단계의 메모리 환경으로만 받으며, 임시 keychain·인증서 파일은 job 종료 시
삭제합니다.

## 서명된 빌드 실행

1. Actions에서 **Sign distribution packages**를 선택합니다.
2. 실행 branch는 `main`으로 두고 `source_tag`에 기존 버전 tag를 입력합니다.
3. `distribution-signing` Environment가 승인되면 macOS 앱·DMG 서명과 공증, Windows 설치 파일 Authenticode
   서명을 수행합니다.
4. Windows job은 서명을 확인한 뒤 깨끗한 hosted runner에서 설치, 첫 창 표시, 업데이트, 제거와 사용자 데이터를
   검사합니다. macOS job은 앱과 DMG의 서명·공증 티켓을 검증하고 DMG mount·복사·교체·제거를 검사합니다.
5. `AeroDesk-macos-arm64-signed-*`와 `AeroDesk-windows-x64-signed-*` artifact를 확인합니다. Artifact 보관 기간은
   1일입니다.

이 workflow는 공개 GitHub Release를 만들지 않습니다. macOS hosted runner의 GUI/TCC 첫 실행은 확인하지 않으며,
서명된 artifact가 만들어지기 전까지 일반 배포용 서명·공증을 완료한 것으로 보지 않습니다.
