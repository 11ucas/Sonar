param(
  [string]$Base = (Split-Path -Parent $PSScriptRoot),
  [string]$Baseline = (Join-Path $PSScriptRoot 'perf-hotpaths-windows.env')
)
$ErrorActionPreference = 'Stop'
$bin = Join-Path $Base 'win-bench\sonar.exe'
$pdf = Join-Path $Base 'tiny.pdf'
$cfg = @{}
Get-Content $Baseline | ForEach-Object {
  if ($_ -match '^([A-Z0-9_]+)=(.*)$') { $cfg[$Matches[1]] = $Matches[2] }
}
function Limit($b, $t, $f) { return [double]$b * (1 + [double]$t / 100) + [double]$f }
function Start-App($sample, $argsList) {
  $env:HOME = $sample
  $env:XDG_CONFIG_HOME = Join-Path $sample '.config'
  $env:XDG_DATA_HOME = Join-Path $sample '.local\share'
  $env:SONAR_STARTUP_PROFILE = '1'
  $psi = New-Object System.Diagnostics.ProcessStartInfo
  $psi.FileName = $bin
  $psi.Arguments = $argsList
  $psi.UseShellExecute = $false
  $psi.RedirectStandardOutput = $true
  $psi.RedirectStandardError = $true
  return [System.Diagnostics.Process]::Start($psi)
}
function Stop-App($p) {
  try { if (-not $p.HasExited) { $p.Kill() } } catch {}
  try { $p.WaitForExit(2000) | Out-Null } catch {}
}
function Wait-Pattern($file, $pattern, $timeoutSec) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  while ($sw.Elapsed.TotalSeconds -lt $timeoutSec) {
    if (Test-Path $file) {
      $txt = Get-Content $file -Raw -ErrorAction SilentlyContinue
      if ($txt -match $pattern) { return $true }
    }
    Start-Sleep -Milliseconds 50
  }
  return $false
}
function Startup-Metric($file, $pattern) {
  $line = Get-Content $file | Where-Object { $_ -match $pattern } | Select-Object -First 1
  if ($line -match '^\+?\s*(\d+)ms') { return [int]$Matches[1] }
  return 0
}
function Dir-Load-Metric($file) {
  $line = Get-Content $file | Where-Object { $_ -match 'ui\.initial_dir_load' } | Select-Object -First 1
  if ($line -match 'dur=([0-9.]+)(ms|µs|us|s)') {
    $v = [double]$Matches[1]; $u = $Matches[2]
    if ($u -eq 's') { return $v * 1000 }
    if ($u -eq 'ms') { return $v }
    if ($u -eq 'µs' -or $u -eq 'us') { return $v / 1000 }
  }
  return 0
}
function Cache-Ready($dir) {
  if (-not (Test-Path $dir)) { return $false }
  $f = Get-ChildItem -Path $dir -Recurse -File -ErrorAction SilentlyContinue | Select-Object -First 1
  return ($null -ne $f)
}
$root = Join-Path $Base 'win-hot'
if (Test-Path $root) { Remove-Item -Recurse -Force $root }
$dir10k = Join-Path $root 'flat-10000'
New-Item -ItemType Directory -Path $dir10k -Force | Out-Null
for ($i = 1; $i -le 10000; $i++) { [System.IO.File]::WriteAllText((Join-Path $dir10k ("file_$i.txt")), '') }
$sample = Join-Path $root 'sample-10k'
New-Item -ItemType Directory -Path $sample -Force | Out-Null
$log = Join-Path $sample '.local\share\sonar\startup.log'
$p = Start-App $sample "`"$dir10k`""
if (-not (Wait-Pattern $log 'ui\.first_frame' 30)) { throw '10k launch did not reach first frame' }
Wait-Pattern $log 'ui\.initial_dir_load' 3 | Out-Null
Start-Sleep -Milliseconds 100
$ff = Startup-Metric $log 'ui\.first_frame'
$dl = Dir-Load-Metric $log
$handles = 0; $rssMb = 0
try { $p.Refresh(); $handles = $p.HandleCount; $rssMb = [math]::Round($p.WorkingSet64 / 1MB, 1) } catch {}
Stop-App $p

$pdfSample = Join-Path $root 'sample-pdf'
New-Item -ItemType Directory -Path $pdfSample -Force | Out-Null
$pdfLog = Join-Path $pdfSample '.local\share\sonar\startup.log'
$cacheDir = Join-Path $pdfSample '.local\share\sonar\pdfium-cache'
$p = Start-App $pdfSample "`"$pdf`""
Wait-Pattern $pdfLog 'ui\.first_frame' 30 | Out-Null
$sw = [System.Diagnostics.Stopwatch]::StartNew()
while (-not (Cache-Ready $cacheDir) -and $sw.Elapsed.TotalSeconds -lt 20) { Start-Sleep -Milliseconds 100 }
Start-Sleep -Milliseconds 500
$coldRss = 0; try { $p.Refresh(); $coldRss = [math]::Round($p.WorkingSet64 / 1MB, 1) } catch {}
Stop-App $p
$cacheOk = Cache-Ready $cacheDir
Remove-Item $pdfLog -Force -ErrorAction SilentlyContinue
$p = Start-App $pdfSample "`"$pdf`""
Wait-Pattern $pdfLog 'ui\.first_frame' 30 | Out-Null
Start-Sleep -Seconds 3
$warmRss = 0; try { $p.Refresh(); $warmRss = [math]::Round($p.WorkingSet64 / 1MB, 1) } catch {}
Stop-App $p

$pwSample = Join-Path $root 'sample-prewarm'
New-Item -ItemType Directory -Path $pwSample -Force | Out-Null
$pwCache = Join-Path $pwSample '.local\share\sonar\pdfium-cache'
$sw = [System.Diagnostics.Stopwatch]::StartNew()
$p = Start-App $pwSample ''
while (-not (Cache-Ready $pwCache) -and $sw.Elapsed.TotalSeconds -lt 20) { Start-Sleep -Milliseconds 100 }
$prewarmMs = [math]::Round($sw.Elapsed.TotalMilliseconds)
$parentRss = 0; try { $p.Refresh(); $parentRss = [math]::Round($p.WorkingSet64 / 1MB, 1) } catch {}
Stop-App $p
Remove-Item (Join-Path $pwSample '.local\share\sonar\startup.log') -Force -ErrorAction SilentlyContinue
$sw2 = [System.Diagnostics.Stopwatch]::StartNew()
$p = Start-App $pwSample "`"$pdf`""
$readyMs = 99999
while ($sw2.Elapsed.TotalSeconds -lt 5) {
  try { $p.Refresh(); if ($p.WorkingSet64 / 1MB -ge 170) { $readyMs = [math]::Round($sw2.Elapsed.TotalMilliseconds); break } } catch {}
  Start-Sleep -Milliseconds 20
}
$pwRss = 0; try { $p.Refresh(); $pwRss = [math]::Round($p.WorkingSet64 / 1MB, 1) } catch {}
Stop-App $p

$ffLimit = Limit $cfg['HOT_DIR10K_FIRST_FRAME_BASE_MS'] $cfg['HOT_DIR10K_FIRST_FRAME_TOLERANCE_PCT'] $cfg['HOT_DIR10K_FIRST_FRAME_NOISE_FLOOR_MS']
$handlesLimit = [double]$cfg['HOT_DIR10K_MAX_HANDLES']
$coldLimit = Limit $cfg['HOT_PDF_COLD_RSS_BASE_MIB'] $cfg['HOT_PDF_COLD_RSS_TOLERANCE_PCT'] $cfg['HOT_PDF_COLD_RSS_NOISE_FLOOR_MIB']
$warmLimit = Limit $cfg['HOT_PDF_WARM_RSS_BASE_MIB'] $cfg['HOT_PDF_WARM_RSS_TOLERANCE_PCT'] $cfg['HOT_PDF_WARM_RSS_NOISE_FLOOR_MIB']
$prewarmLimit = Limit $cfg['HOT_PDF_PREWARM_BASE_MS'] $cfg['HOT_PDF_PREWARM_TOLERANCE_PCT'] $cfg['HOT_PDF_PREWARM_NOISE_FLOOR_MS']
$readyLimit = Limit $cfg['HOT_PDF_PREWARMED_READY_BASE_MS'] $cfg['HOT_PDF_PREWARMED_READY_TOLERANCE_PCT'] $cfg['HOT_PDF_PREWARMED_READY_NOISE_FLOOR_MS']
function St($v, $l) { if ([double]$v -gt [double]$l) { return 'FAIL' } else { return 'PASS' } }
$rows = @(
  @('10k dir first frame', "$ff ms", "$([math]::Round($ffLimit)) ms", (St $ff $ffLimit)),
  @('10k dir handles', "$handles", "$([math]::Round($handlesLimit))", (St $handles $handlesLimit)),
  @('PDF cold-cache RSS', "$coldRss MiB", "$([math]::Round($coldLimit,1)) MiB", (St $coldRss $coldLimit)),
  @('PDF warm-cache RSS', "$warmRss MiB", "$([math]::Round($warmLimit,1)) MiB", (St $warmRss $warmLimit)),
  @('PDF prewarm time', "$prewarmMs ms", "$([math]::Round($prewarmLimit)) ms", (St $prewarmMs $prewarmLimit)),
  @('PDF prewarmed open ready', "$readyMs ms", "$([math]::Round($readyLimit)) ms", (St $readyMs $readyLimit))
)
$overall = 'PASS'
foreach ($r in $rows) { if ($r[3] -eq 'FAIL') { $overall = 'FAIL' } }
Write-Output "## Windows hot-path guard: $overall"
Write-Output ("10k_dir_load_ms=$([math]::Round($dl,2)) prewarm_parent_rss_mib=$parentRss prewarmed_rss_mib=$pwRss cache_ok=$cacheOk")
foreach ($r in $rows) { Write-Output ("| {0} | {1} | {2} | {3} |" -f $r[0], $r[1], $r[2], $r[3]) }
if ($overall -ne 'PASS') { exit 1 }
