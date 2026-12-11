param(
    [Parameter(Mandatory = $true)]
    [string]$InstallerPath,
    [Parameter(Mandatory = $true)]
    [string]$IdentityProbePath,
    [Parameter(Mandatory = $false)]
    [string]$UiChecksAssemblyPath,
    [switch]$SimulateMissingWebView2Runtime
)

$ErrorActionPreference = 'Stop'
$installDirectory = Join-Path $env:RUNNER_TEMP 'AeroDesk Installer Smoke\Install'
$appDataRoot = Join-Path $env:RUNNER_TEMP 'AeroDesk Installer Smoke\AppData'
$pairedDirectory = Join-Path $appDataRoot 'AeroDesk'
$pairedFile = Join-Path $pairedDirectory 'paired-devices.json'
$application = Join-Path $installDirectory 'AeroDesk.WindowsClient.exe'
$uninstaller = Join-Path $installDirectory 'unins000.exe'

function Invoke-Setup {
    param([string]$Path, [string]$LogPath)
    $arguments = "/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /SP- /DIR=`"$installDirectory`" /LOG=`"$LogPath`""
    $process = Start-Process -FilePath $Path -ArgumentList $arguments -Wait -PassThru
    if ($process.ExitCode -notin @(0, 3010)) {
        throw "AeroDesk setup failed with exit code $($process.ExitCode)."
    }
}

function Get-WebView2RuntimeVersion {
    $registryKeys = @(
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
        'HKCU:\Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
    )
    foreach ($registryKey in $registryKeys) {
        $version = (Get-ItemProperty -LiteralPath $registryKey -Name pv -ErrorAction SilentlyContinue).pv
        if (-not [string]::IsNullOrWhiteSpace($version) -and $version -ne '0.0.0.0') {
            return $version
        }
    }
    return $null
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
if ($UiChecksAssemblyPath -and -not (Test-Path -LiteralPath $UiChecksAssemblyPath)) {
    throw "UI checks assembly not found: $UiChecksAssemblyPath"
}

New-Item -ItemType Directory -Path $pairedDirectory -Force | Out-Null
[System.IO.File]::WriteAllText(
    $pairedFile,
    '{"version":1,"devices":[]}',
    [System.Text.UTF8Encoding]::new($false)
)
$env:APPDATA = $appDataRoot
$identityBefore = Get-IdentityId
$smokeDirectory = Split-Path -Parent $pairedDirectory
$installLog = Join-Path $smokeDirectory 'first-install.log'
$updateLog = Join-Path $smokeDirectory 'update.log'
$runtimeBefore = Get-WebView2RuntimeVersion
if ($SimulateMissingWebView2Runtime) {
    # GitHub's Windows image preinstalls WebView2. Remove its documented
    # EdgeUpdate registration so setup takes the missing-runtime branch.
    foreach ($registryKey in @(
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
        'HKCU:\Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
    )) {
        if (Test-Path -LiteralPath $registryKey) {
            Remove-Item -LiteralPath $registryKey -Recurse -Force
        }
    }
    $runtimeBefore = Get-WebView2RuntimeVersion
    if ($runtimeBefore) {
        throw 'Could not clear the WebView2 Runtime registration for the cold-install smoke test.'
    }
    Write-Host 'Cleared the documented EdgeUpdate Runtime registration so setup must run the bootstrapper.'
}
if ($runtimeBefore) {
    Write-Host "WebView2 Runtime is already installed before setup: $runtimeBefore"
} else {
    Write-Host 'WebView2 Runtime is absent before setup; the installer must install it.'
}

Invoke-Setup -Path $InstallerPath -LogPath $installLog
if ($SimulateMissingWebView2Runtime -and
    -not (Select-String -LiteralPath $installLog -SimpleMatch 'WebView2 Runtime not found; running bootstrapper.' -Quiet)) {
    throw 'The installer did not run the WebView2 bootstrapper for the missing-runtime smoke test.'
}
$runtimeAfterInstall = Get-WebView2RuntimeVersion
if (-not $runtimeAfterInstall) {
    throw 'The installer completed without making the WebView2 Runtime available.'
}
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
$windowVisible = $false
for ($attempt = 0; $attempt -lt 15; $attempt++) {
    $appProcess.Refresh()
    if ($appProcess.HasExited) {
        throw "Installed AeroDesk exited during startup with code $($appProcess.ExitCode)."
    }
    if ($appProcess.MainWindowHandle -ne 0) {
        $windowVisible = $true
        break
    }
    Start-Sleep -Seconds 1
}
if (-not $windowVisible) {
    throw 'Installed AeroDesk did not create its main window.'
}

if ($UiChecksAssemblyPath) {
    & dotnet $UiChecksAssemblyPath --verify-installed-app $appProcess.Id
} else {
    & dotnet run --project windows/AeroDesk.WindowsClient.UiChecks/AeroDesk.WindowsClient.UiChecks.csproj `
        --configuration Release --no-build -- --verify-installed-app $appProcess.Id
}
if ($LASTEXITCODE -ne 0) {
    throw "Installed AeroDesk WebView2 readiness check failed with exit code $LASTEXITCODE."
}

$null = $appProcess.CloseMainWindow()
if (-not $appProcess.WaitForExit(5000)) {
    Stop-Process -Id $appProcess.Id -Force -ErrorAction SilentlyContinue
}

# Re-running the stable AppId installer models an in-place update.
Invoke-Setup -Path $InstallerPath -LogPath $updateLog
if (-not (Select-String -LiteralPath $updateLog -SimpleMatch 'WebView2 Runtime already installed; bootstrapper skipped.' -Quiet)) {
    throw 'The update did not detect and skip the already-installed WebView2 Runtime.'
}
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
