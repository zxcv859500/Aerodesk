#define AppName "AeroDesk"
#ifndef AppVersion
#define AppVersion "0.1.0"
#endif
#define AppPublisher "AeroDesk"
#define AppExeName "AeroDesk.WindowsClient.exe"
#define WebView2RuntimeClientId "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

[Setup]
AppId={{D64A0C47-3DB8-4CF3-9721-43E6A770036D}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={localappdata}\Programs\AeroDesk
DefaultGroupName={#AppName}
DisableDirPage=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
Uninstallable=yes
UninstallDisplayName={#AppName}
UninstallDisplayIcon={app}\{#AppExeName}
OutputDir=..\dist
OutputBaseFilename=AeroDesk-Setup-windows-x64
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
VersionInfoVersion={#AppVersion}.0
VersionInfoCompany={#AppPublisher}
VersionInfoDescription={#AppName} Setup
VersionInfoProductName={#AppName}

[Files]
Source: "..\build\windows-publish\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\build\MicrosoftEdgeWebView2Setup.exe"; DestDir: "{tmp}"; Flags: dontcopy

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExeName}"; WorkingDir: "{app}"

[Run]
Filename: "{app}\{#AppExeName}"; Description: "Launch AeroDesk"; Flags: postinstall skipifsilent nowait

[Code]
function HasWebView2Runtime(RootKey: Integer; SubKey: String): Boolean;
var
  Version: String;
begin
  Version := '';
  Result := RegQueryStringValue(RootKey, SubKey, 'pv', Version) and
    (Version <> '') and (Version <> '0.0.0.0');
end;

function IsWebView2RuntimeInstalled: Boolean;
begin
  Result := HasWebView2Runtime(
      HKLM,
      'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{#WebView2RuntimeClientId}') or
    HasWebView2Runtime(
      HKCU,
      'Software\Microsoft\EdgeUpdate\Clients\{#WebView2RuntimeClientId}');
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  if IsWebView2RuntimeInstalled then
  begin
    Log('WebView2 Runtime already installed; bootstrapper skipped.');
    Exit;
  end;

  Log('WebView2 Runtime not found; running bootstrapper.');
  ExtractTemporaryFile('MicrosoftEdgeWebView2Setup.exe');
  if not Exec(ExpandConstant('{tmp}\MicrosoftEdgeWebView2Setup.exe'), '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Result := 'Could not start the Microsoft Edge WebView2 Runtime installer.'
  else if ResultCode = 3010 then
  begin
    NeedsRestart := True;
    Log('WebView2 Runtime installation requires a system restart.');
  end
  else if ResultCode <> 0 then
    Result := Format('The Microsoft Edge WebView2 Runtime installer failed with exit code %d.', [ResultCode]);
end;
