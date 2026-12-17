$ErrorActionPreference = 'Stop'

$buildDirectory = Join-Path $env:GITHUB_WORKSPACE 'build'
New-Item -ItemType Directory -Path $buildDirectory -Force | Out-Null

# WebView2 remains evergreen; authenticate Microsoft's signature before bundling it.
$webViewBootstrapper = Join-Path $buildDirectory 'MicrosoftEdgeWebView2Setup.exe'
Invoke-WebRequest 'https://go.microsoft.com/fwlink/p/?LinkId=2124703' -OutFile $webViewBootstrapper
$webViewSignature = Get-AuthenticodeSignature -FilePath $webViewBootstrapper
if ($webViewSignature.Status -ne 'Valid') {
    throw "WebView2 bootstrapper signature status is $($webViewSignature.Status)."
}
$webViewSigner = $webViewSignature.SignerCertificate.GetNameInfo(
    [System.Security.Cryptography.X509Certificates.X509NameType]::SimpleName,
    $false
)
if ($webViewSigner -ne 'Microsoft Corporation') {
    throw "Unexpected WebView2 bootstrapper signer: $webViewSigner"
}

# Update the versioned URL and digest together from an official Inno Setup release.
$innoSetupVersion = '7.1.1'
$innoSetupInstaller = Join-Path $buildDirectory "innosetup-$innoSetupVersion-x64.exe"
$innoSetupUrl = "https://github.com/jrsoftware/issrc/releases/download/is-7_1_1/innosetup-$innoSetupVersion-x64.exe"
$innoSetupSha256 = '8a5a6711c3766a6e5fb74f280ba0e3551e719ce94538d901fdbd1f8f9920b3f0'
Invoke-WebRequest $innoSetupUrl -OutFile $innoSetupInstaller
$actualSha256 = (Get-FileHash -LiteralPath $innoSetupInstaller -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actualSha256 -ne $innoSetupSha256) {
    throw "Inno Setup $innoSetupVersion SHA-256 mismatch: $actualSha256"
}
$installerProcess = Start-Process -FilePath $innoSetupInstaller `
    -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/SP-' `
    -Wait -PassThru
if ($installerProcess.ExitCode -ne 0) {
    throw "Inno Setup $innoSetupVersion installation failed with exit code $($installerProcess.ExitCode)."
}

$compilerCandidates = @(
    (Join-Path $env:ProgramFiles 'Inno Setup 7\ISCC.exe'),
    (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 7\ISCC.exe')
)
$compiler = $compilerCandidates | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1
if (-not $compiler) {
    throw "Inno Setup $innoSetupVersion compiler was not found in its expected install locations."
}
