# Builds SnatchPark VPN for Windows x64 on a Windows machine:
#   dist\spvpn-windows-VERSION-x64.msi  (app + service + wintun)
#   dist\spvpn-windows-VERSION-x64.zip  (spvpn.exe + wintun.dll, no GUI)
# Needs: Go, Flutter, .NET SDK (for the WiX tool), internet (wintun, WiX).
# Run from the repository root: pwsh packaging/windows/build.ps1
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = (Resolve-Path "$PSScriptRoot\..\..").Path
Set-Location $root
$v = (Get-Content VERSION -Raw).Trim()
# Same forms as scripts/version.sh: X.Y.Z or X.Y.Z-rc.N.
if ($v -notmatch '^(\d+)\.(\d+)\.(\d+)(-rc\.([1-9]|[1-8]\d|9[0-8]))?$') { throw "bad VERSION '$v'" }
$num = "$($Matches[1]).$($Matches[2]).$($Matches[3])"
# Windows version fields are at most 65535: the build number is N (rc.N) or 99.
$code = if ($Matches[5]) { [int]$Matches[5] } else { 99 }
$bin = "$root\build\windows\bin"
$dist = "$root\dist"
New-Item -ItemType Directory -Force $bin, $dist | Out-Null

Write-Host "==> spvpn.exe (service and CLI)"
$env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
go build -trimpath -ldflags "-s -w -X main.version=$v" -o "$bin\spvpn.exe" ./clients/windows/cmd/spvpn

Write-Host "==> wintun.dll"
$zip = "$root\build\windows\wintun.zip"
Invoke-WebRequest https://www.wintun.net/builds/wintun-0.14.1.zip -OutFile $zip
$sha = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
if ($sha -ne '07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51') { throw "wintun.zip SHA256 $sha does not match" }
Expand-Archive $zip "$root\build\windows\wintun" -Force
Copy-Item "$root\build\windows\wintun\wintun\bin\amd64\wintun.dll" $bin
Copy-Item "$root\build\windows\wintun\wintun\LICENSE.txt" "$bin\wintun-LICENSE.txt"

Write-Host "==> Flutter app"
Push-Location apps/spvpn
flutter pub get
flutter build windows --release --build-name $num --build-number $code
Pop-Location
$app = "$root\apps\spvpn\build\windows\x64\runner\Release"
# Visual C++ runtime next to the app: a new Windows may not have it.
foreach ($dll in 'msvcp140.dll', 'vcruntime140.dll', 'vcruntime140_1.dll') {
  Copy-Item "$env:SystemRoot\System32\$dll" $app
}

Write-Host "==> MSI"
if (-not (Get-Command wix -ErrorAction SilentlyContinue)) {
  dotnet tool install --global wix --version 5.0.2
  $env:PATH += ";$env:USERPROFILE\.dotnet\tools"
}
wix extension add -g WixToolset.Firewall.wixext/5.0.2
$msi = "$dist\spvpn-windows-$v-x64.msi"
wix build packaging/windows/spvpn.wxs -arch x64 -ext WixToolset.Firewall.wixext `
  -d "Version=$num.$code" -d "AppDir=$app" -d "BinDir=$bin" `
  -d "IconFile=$root\apps\spvpn\windows\runner\resources\app_icon.ico" -o $msi

Write-Host "==> zip (CLI and service, no GUI)"
Compress-Archive -Force -Path "$bin\spvpn.exe", "$bin\wintun.dll", "$bin\wintun-LICENSE.txt" `
  -DestinationPath "$dist\spvpn-windows-$v-x64.zip"
Get-ChildItem $dist | Format-Table Name, Length
