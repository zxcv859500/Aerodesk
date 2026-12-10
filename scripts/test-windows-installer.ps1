param(
    [Parameter(Mandatory = $true)]
    [string]$InstallerPath,
    [Parameter(Mandatory = $true)]
    [string]$IdentityProbePath
)

$ErrorActionPreference = 'Stop'
$installDirectory = Join-Path $env:RUNNER_TEMP 'AeroDesk Installer Smoke\Install'
$appDataRoot = Join-Path $env:RUNNER_TEMP 'AeroDesk Installer Smoke\AppData'
$pairedDirectory = Join-Path $appDataRoot 'AeroDesk'
$pairedFile = Join-Path $pairedDirectory 'paired-devices.json'
$application = Join-Path $installDirectory 'AeroDesk.WindowsClient.exe'
$uninstaller = Join-Path $installDirectory 'unins000.exe'

function Invoke-Setup {
    param([string]$Path)
    $arguments = "/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /SP- /DIR=`"$installDirectory`""
    $process = Start-Process -FilePath $Path -ArgumentList $arguments -Wait -PassThru
    if ($process.ExitCode -ne 0) {
        throw "AeroDesk setup failed with exit code $($process.ExitCode)."
    }
}

function Get-IdentityId {
    $output = & $IdentityProbePath
    if ($LASTEXITCODE -ne 0) {
        throw "Could not read the Windows Credential Manager identity (exit $LASTEXITCODE)."
    }
    $identityId = ($output | Out-String).Trim()
    if ($identityId -notmatch '^[0-9a-f]{64}$') {
        throw 'The identity probe returned an invalid public device ID.'
    }
    return $identityId
}

if (-not (Test-Path -LiteralPath $InstallerPath)) {
    throw "Installer not found: $InstallerPath"
}
if (-not (Test-Path -LiteralPath $IdentityProbePath)) {
    throw "Identity probe not found: $IdentityProbePath"
}

New-Item -ItemType Directory -Path $pairedDirectory -Force | Out-Null
[System.IO.File]::WriteAllText(
    $pairedFile,
    '{"version":1,"devices":[]}',
    [System.Text.UTF8Encoding]::new($false)
)
$env:APPDATA = $appDataRoot
$identityBefore = Get-IdentityId

Invoke-Setup -Path $InstallerPath
foreach ($required in @(
    $application,
    (Join-Path $installDirectory 'aerodesk-client.exe'),
    (Join-Path $installDirectory 'web\windows-viewer.html'),
    (Join-Path $installDirectory 'web\windows-viewer.js'),
    (Join-Path $installDirectory 'web\windows-viewer-protocol.js'),
    (Join-Path $installDirectory 'web\input.js'),
    (Join-Path $installDirectory 'web\recovery.js'),
    (Join-Path $installDirectory 'THIRD_PARTY_NOTICES.md'),
    (Join-Path $installDirectory 'Microsoft.Web.WebView2.Core.dll')
)) {
    if (-not (Test-Path -LiteralPath $required)) {
        throw "Installed package is missing required file: $required"
    }
}

$appProcess = Start-Process -FilePath $application -PassThru
$windowReady = $false
for ($attempt = 0; $attempt -lt 15; $attempt++) {
    $appProcess.Refresh()
    if ($appProcess.HasExited) {
        throw "Installed AeroDesk exited during startup with code $($appProcess.ExitCode)."
    }
    if ($appProcess.MainWindowHandle -ne 0) {
        $windowReady = $true
        break
    }
    Start-Sleep -Seconds 1
}
if (-not $windowReady) {
    throw 'Installed AeroDesk did not create its main window.'
}
$null = $appProcess.CloseMainWindow()
if (-not $appProcess.WaitForExit(5000)) {
    Stop-Process -Id $appProcess.Id -Force -ErrorAction SilentlyContinue
}

# Re-running the stable AppId installer models an in-place update.
Invoke-Setup -Path $InstallerPath
if (-not (Test-Path -LiteralPath $pairedFile)) {
    throw 'The update removed paired-device metadata from AppData.'
}
if ((Get-IdentityId) -ne $identityBefore) {
    throw 'The update changed the Windows Credential Manager identity.'
}

if (-not (Test-Path -LiteralPath $uninstaller)) {
    throw 'The installation did not create an uninstaller.'
}
$uninstall = Start-Process -FilePath $uninstaller -ArgumentList '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART' -Wait -PassThru
if ($uninstall.ExitCode -ne 0) {
    throw "AeroDesk uninstall failed with exit code $($uninstall.ExitCode)."
}
if (Test-Path -LiteralPath $application) {
    throw 'Uninstall left the application executable in the install directory.'
}
if (-not (Test-Path -LiteralPath $pairedFile)) {
    throw 'Uninstall removed paired-device metadata from AppData.'
}
if ((Get-IdentityId) -ne $identityBefore) {
    throw 'Uninstall changed the Windows Credential Manager identity.'
}

Write-Host 'Windows install, launch, update, user-data preservation, and uninstall passed.'
