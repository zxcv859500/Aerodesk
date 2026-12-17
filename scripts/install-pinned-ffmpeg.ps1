$ErrorActionPreference = 'Stop'

$packageVersion = '9.1.0'
$packageSha256 = '485a1b7ca4c35e0bf2a87971ed4ba21681de90db035aee4e6ee822abc05cad05'
$feedDirectory = Join-Path $env:RUNNER_TEMP 'aerodesk-pinned-chocolatey-feed'
$packagePath = Join-Path $feedDirectory "ffmpeg.$packageVersion.nupkg"
New-Item -ItemType Directory -Path $feedDirectory -Force | Out-Null
Invoke-WebRequest "https://packages.chocolatey.org/ffmpeg.$packageVersion.nupkg" -OutFile $packagePath

$actualSha256 = (Get-FileHash -LiteralPath $packagePath -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actualSha256 -ne $packageSha256) {
    throw "FFmpeg $packageVersion Chocolatey package SHA-256 mismatch: $actualSha256"
}

& choco install ffmpeg --version=$packageVersion --exact --source=$feedDirectory --yes --no-progress
if ($LASTEXITCODE -ne 0) {
    throw "FFmpeg $packageVersion installation failed with exit code $LASTEXITCODE."
}
