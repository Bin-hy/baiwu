param(
    [ValidateSet("x64", "arm64")]
    [string]$Arch = "x64",
    [string]$Version = $env:BINERP_VERSION
)

$ErrorActionPreference = "Stop"
$WindowDir = $PSScriptRoot
$RepoRoot = Split-Path $WindowDir -Parent
$GoArch = if ($Arch -eq "x64") { "amd64" } else { "arm64" }
$RustTarget = if ($Arch -eq "x64") { "x86_64-pc-windows-msvc" } else { "aarch64-pc-windows-msvc" }
$EtArch = if ($Arch -eq "x64") { "x86_64" } else { "arm64" }
$EtVersion = "v2.7.1"
$ServiceDir = Join-Path $WindowDir "service"
$UiDir = Join-Path $WindowDir "ui"
$TauriConfig = Join-Path $UiDir "src-tauri\tauri.conf.json"
$ResourceDir = Join-Path $UiDir "src-tauri\resources\service"
$DistDir = Join-Path $WindowDir "dist"

if (-not $Version) {
    $Version = (Get-Content $TauriConfig -Raw | ConvertFrom-Json).version
}
$Version = $Version.TrimStart("v")
$ConfigOverride = @{ version = $Version } | ConvertTo-Json -Compress

Write-Host "Building BAIWU Windows $Arch $Version"
New-Item -ItemType Directory -Force -Path $ResourceDir, $DistDir | Out-Null
Get-ChildItem $ResourceDir -Force | Where-Object { $_.Name -ne ".gitkeep" } | Remove-Item -Recurse -Force

Push-Location $ServiceDir
$env:GOOS = "windows"
$env:GOARCH = $GoArch
$env:CGO_ENABLED = "0"
go test ./...
go build -trimpath -ldflags "-s -w" -o (Join-Path $ResourceDir "baiwu-service.exe") .
Pop-Location

$EtZip = Join-Path $WindowDir ".ci\easytier-windows-$Arch.zip"
$EtExtract = Join-Path $WindowDir ".ci\easytier-windows-$Arch"
New-Item -ItemType Directory -Force -Path (Split-Path $EtZip -Parent) | Out-Null
if (-not (Test-Path $EtZip)) {
    $EtUrl = "https://github.com/EasyTier/EasyTier/releases/download/$EtVersion/easytier-windows-$EtArch-$EtVersion.zip"
    Write-Host "Downloading $EtUrl"
    Invoke-WebRequest -Uri $EtUrl -OutFile $EtZip
}
if (-not (Test-Path $EtExtract)) {
    Expand-Archive -Path $EtZip -DestinationPath $EtExtract -Force
}
$EtRoot = Get-ChildItem $EtExtract -Directory | Select-Object -First 1
foreach ($name in @("easytier-core.exe", "wintun.dll", "Packet.dll", "WinDivert64.sys")) {
    $source = Join-Path $EtRoot.FullName $name
    if (-not (Test-Path $source)) { throw "EasyTier package missing $name" }
    Copy-Item $source (Join-Path $ResourceDir $name) -Force
}

Push-Location $UiDir
npm ci
if (-not $env:BINERP_BASE_URL) {
    $env:BINERP_BASE_URL = "https://baiwu.gataccay.com"
}
npm run tauri build -- --target $RustTarget --config $ConfigOverride
Pop-Location

$Msi = Get-ChildItem (Join-Path $UiDir "src-tauri\target\$RustTarget\release\bundle\msi\*.msi") | Select-Object -First 1
if (-not $Msi) { throw "Tauri MSI was not produced" }
$Target = Join-Path $DistDir "BAIWU-Windows-$Arch.msi"
Copy-Item $Msi.FullName $Target -Force
$hash = (Get-FileHash -Algorithm SHA256 $Target).Hash.ToLower()
$leaf = Split-Path $Target -Leaf
Set-Content -NoNewline -Path "$Target.sha256" -Value "$hash  $leaf`n"
Write-Host "MSI: $Target"
