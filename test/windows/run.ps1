# Windows peer test (administrator; GitHub windows-latest runner).
# Installs the MSI, enrolls over the local API, checks the wintun adapter,
# its address and route, down/up, logout, the app start, and uninstall.
#   pwsh test/windows/run.ps1 -Msi dist\spvpn-windows-X-x64.msi -Server bin\spvpn-server.exe
param([Parameter(Mandatory)][string]$Msi, [Parameter(Mandatory)][string]$Server)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path "$PSScriptRoot\..\..").Path
$script:pass = 0; $script:fail = 0
function Ok($m) { Write-Host "PASS: $m"; $script:pass++ }
function Bad($m) { Write-Host "FAIL: $m"; $script:fail++ }
function Check($cond, $m) { if ($cond) { Ok $m } else { Bad $m } }

$W = Join-Path ([IO.Path]::GetTempPath()) 'spvpn-win'
Remove-Item -Recurse -Force $W -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force $W | Out-Null
$env:SPVPN_COOKIES = "$W\cookies.txt"
$url = 'http://127.0.0.1:18090'

Write-Host '==> server'
$db = ($W -replace '\\', '/') + '/spvpn.db'
@"
listen: "127.0.0.1:18090"
db_path: "$db"
stun_listen: "127.0.0.1:3478"
turn_public_ip: "127.0.0.1"
turn_min_port: 49500
turn_max_port: 49550
"@ | Set-Content "$W\server.yaml"
$srv = Start-Process -FilePath (Resolve-Path $Server) -ArgumentList '-config', "$W\server.yaml" -PassThru `
  -RedirectStandardError "$W\server.log" -RedirectStandardOutput "$W\server.out"
for ($i = 0; $i -lt 50; $i++) {
  try { Invoke-WebRequest "$url/api/health" -UseBasicParsing | Out-Null; break } catch { Start-Sleep -Milliseconds 200 }
}
function Api { $out = python "$root\test\e2e\api.py" $url @args; if ($LASTEXITCODE) { throw "api $args failed" }; $out }
Api login admin admin | Out-Null
Api password admin 'windows-test-pass' | Out-Null
$key = (Api authkey).Trim()
Api rule '*' '*' | Out-Null

Write-Host '==> install the MSI'
$p = Start-Process msiexec -ArgumentList '/i', "`"$((Resolve-Path $Msi).Path)`"", '/qn', '/l*v', "`"$W\msi-install.log`"" -Wait -PassThru
Check ($p.ExitCode -eq 0) "MSI installs (exit $($p.ExitCode))"
$dir = "$env:ProgramFiles\SnatchPark VPN"
$exe = "$dir\spvpn.exe"
Check (Test-Path "$dir\SnatchParkVPN.exe") 'app installed'
Check (Test-Path "$dir\wintun.dll") 'wintun.dll installed'
Check (Test-Path "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\SnatchPark VPN.lnk") 'Start menu shortcut'
$svc = Get-Service SnatchParkVPN -ErrorAction SilentlyContinue
Check ($svc -and $svc.Status -eq 'Running') "service running ($($svc.Status))"
Check ($svc -and $svc.StartType -eq 'Automatic') 'service starts automatically'
$tok = "$env:ProgramData\SnatchPark\localapi.token"
for ($i = 0; $i -lt 50 -and -not (Test-Path $tok); $i++) { Start-Sleep -Milliseconds 200 }
Check (Test-Path $tok) 'local API token written'
$users = (Get-Acl "$env:ProgramData\SnatchPark\private").Access | Where-Object { $_.IdentityReference -match 'Users|Everyone' }
Check (-not $users) 'private folder: no access for Users'
Check ((& $exe version) -eq (Get-Content "$root\VERSION" -Raw).Trim()) 'spvpn version'

function Status { (& $exe status --json | Out-String) | ConvertFrom-Json }
Check (-not (Status).enrolled) 'status: not enrolled'

Write-Host '==> enroll'
& $exe login --server $url --authkey $key --hostname winpeer
Check ($LASTEXITCODE -eq 0) 'login over the local API'
$ip = ''
for ($i = 0; $i -lt 30; $i++) {
  $s = Status
  if ($s.status -and $s.status.overlay_ip) { $ip = $s.status.overlay_ip; break }
  Start-Sleep 1
}
Write-Host "overlay IP: $ip"
Check ($ip -like '100.64.*') 'tunnel up: overlay IP'
Check ((Status).status.approved) 'peer approved (pre-approved key)'
$addr = Get-NetIPAddress -InterfaceAlias SnatchPark -AddressFamily IPv4 -ErrorAction SilentlyContinue
Check ($addr.IPAddress -contains $ip) "adapter SnatchPark has $ip"
$route = Get-NetRoute -DestinationPrefix '100.64.0.0/16' -ErrorAction SilentlyContinue | Where-Object InterfaceAlias -eq 'SnatchPark'
Check ([bool]$route) 'route 100.64.0.0/16 on the adapter'
$mtu = (Get-NetIPInterface -InterfaceAlias SnatchPark -AddressFamily IPv4).NlMtu
Check ($mtu -eq 1280) "MTU 1280 ($mtu)"

Write-Host '==> down and up'
& $exe down
Check (-not (Status).running) 'down: not running'
Start-Sleep 1
Check (-not (Get-NetAdapter -Name SnatchPark -ErrorAction SilentlyContinue)) 'down: adapter removed'
Restart-Service SnatchParkVPN
for ($i = 0; $i -lt 50 -and -not (Test-Path $tok); $i++) { Start-Sleep -Milliseconds 200 }
Start-Sleep 1
Check (-not (Status).running) 'down is kept after a service restart'
& $exe up
for ($i = 0; $i -lt 20 -and -not (Get-NetIPAddress -InterfaceAlias SnatchPark -AddressFamily IPv4 -ErrorAction SilentlyContinue); $i++) { Start-Sleep 1 }
Check ((Status).running) 'up: running'
Restart-Service SnatchParkVPN
$ok = $false
for ($i = 0; $i -lt 30; $i++) { try { if ((Status).status.overlay_ip -eq $ip) { $ok = $true; break } } catch {}; Start-Sleep 1 }
Check $ok 'up is kept after a service restart (same overlay IP)'

Write-Host '==> app starts'
$app = Start-Process "$dir\SnatchParkVPN.exe" -PassThru
Start-Sleep 8
Check (-not $app.HasExited) 'SnatchParkVPN.exe runs (no crash at start)'
if (-not $app.HasExited) { Stop-Process -Id $app.Id -Force }

Write-Host '==> logout and uninstall'
& $exe logout
$s = Status
Check (-not $s.enrolled -and -not $s.running) 'logout: not enrolled, not running'
& $exe logs | Select-Object -Last 15
$p = Start-Process msiexec -ArgumentList '/x', "`"$((Resolve-Path $Msi).Path)`"", '/qn', '/l*v', "`"$W\msi-remove.log`"" -Wait -PassThru
Check ($p.ExitCode -eq 0) "MSI uninstalls (exit $($p.ExitCode))"
Check (-not (Get-Service SnatchParkVPN -ErrorAction SilentlyContinue)) 'service removed'
Check (-not (Test-Path $exe)) 'files removed'

Stop-Process -Id $srv.Id -Force -ErrorAction SilentlyContinue
if ($script:fail -gt 0) {
  Write-Host '--- service log'; Get-Content "$env:ProgramData\SnatchPark\spvpn.log" -Tail 40 -ErrorAction SilentlyContinue
  Write-Host '--- server log'; Get-Content "$W\server.log" -Tail 20 -ErrorAction SilentlyContinue
}
Write-Host "Windows: $($script:pass) passed, $($script:fail) failed"
exit ([int]($script:fail -gt 0))
