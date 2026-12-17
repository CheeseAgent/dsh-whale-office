param([string]$PluginRoot = (Split-Path -Parent $PSScriptRoot))
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type -ReferencedAssemblies System.Drawing -TypeDefinition @'
using System;
using System.Drawing;
using System.Drawing.Imaging;
using System.Runtime.InteropServices;
public static class WhaleImgDiff {
  public static byte[] Rgba(string path, out int width, out int height) {
    using (var src = new Bitmap(path))
    using (var bmp = new Bitmap(src.Width, src.Height, PixelFormat.Format32bppArgb)) {
      using (var g = Graphics.FromImage(bmp)) { g.DrawImageUnscaled(src, 0, 0); }
      width = bmp.Width; height = bmp.Height;
      var data = bmp.LockBits(new Rectangle(0, 0, width, height), ImageLockMode.ReadOnly, PixelFormat.Format32bppArgb);
      byte[] buf = new byte[width * height * 4];
      Marshal.Copy(data.Scan0, buf, 0, buf.Length);
      bmp.UnlockBits(data);
      return buf;
    }
  }
  public static int DiffPixels(string a, string b) {
    int w1, h1, w2, h2;
    var A = Rgba(a, out w1, out h1); var B = Rgba(b, out w2, out h2);
    if (w1 != w2 || h1 != h2) return -1;
    int n = 0;
    for (int i = 0; i < A.Length; i += 4) {
      if (A[i] != B[i] || A[i + 1] != B[i + 1] || A[i + 2] != B[i + 2] || A[i + 3] != B[i + 3]) n++;
    }
    return n;
  }
}
'@

$script:Passed = 0
$script:Failed = 0
function Test-Case([string]$name, [scriptblock]$body) {
  try {
    & $body
    $script:Passed++
    Write-Host "[PASS] $name"
  } catch {
    $script:Failed++
    Write-Host "[FAIL] $name -> $($_.Exception.Message)"
  }
}
function Assert-True([bool]$condition, [string]$message) { if (-not $condition) { throw $message } }
function Assert-Eq($actual, $expected, [string]$message) { if ("$actual" -ne "$expected") { throw "$message (expected=$expected actual=$actual)" } }

$petDir = Join-Path $PluginRoot 'pet'
$petc = Join-Path $petDir 'desktop-pet.ps1'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($petc, [ref]$tokens, [ref]$errors)
function Get-FunctionText([string]$name) {
  $node = $ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $n.Name -eq $name }, $true) | Select-Object -First 1
  if (-not $node) { throw "function $name not found" }
  return $node.Extent.Text
}
function Get-ScriptLiteral([string]$name) {
  $node = $ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.AssignmentStatementAst] -and $n.Left.Extent.Text -eq "`$script:$name" }, $true) | Select-Object -Last 1
  if (-not $node) { throw "assignment `$script:$name not found" }
  return (Invoke-Expression $node.Right.Extent.Text)
}
function Get-PngSize([string]$file) {
  $b = [System.IO.File]::ReadAllBytes($file)
  if ($b.Length -lt 24) { throw "not a PNG: $file" }
  $w = ([int]$b[16] -shl 24) -bor ([int]$b[17] -shl 16) -bor ([int]$b[18] -shl 8) -bor [int]$b[19]
  $h = ([int]$b[20] -shl 24) -bor ([int]$b[21] -shl 16) -bor ([int]$b[22] -shl 8) -bor [int]$b[23]
  return @{ Width = $w; Height = $h }
}

Test-Case 'pet script has valid BOM and syntax' {
  $b = [System.IO.File]::ReadAllBytes($petc)
  Assert-True ($b[0] -eq 0xEF -and $b[1] -eq 0xBB -and $b[2] -eq 0xBF) 'missing UTF-8 BOM'
  Assert-True ($errors.Count -eq 0) ("parse errors: " + (($errors | ForEach-Object Message) -join '; '))
}

Test-Case 'v2.0 asset files and dimensions are intact' {
  $expect = @{
    'whale_spritesheet.png' = @(240, 240); 'empty_chair.png' = @(40, 40)
    'hats_spritesheet.png' = @(320, 40); 'sub_whale_spritesheet.png' = @(112, 48)
    'effects_spritesheet.png' = @(64, 16); 'screen_overlays.png' = @(320, 270); 'door_anim.png' = @(720, 320)
    'office_bg_cutout.png' = @(940, 688); 'office_bg_christmas_cutout.png' = @(940, 688)
    'office_bg_lunar_new_year_cutout.png' = @(940, 688); 'office_bg_halloween_cutout.png' = @(940, 688)
  }
  foreach ($k in $expect.Keys) {
    $p = Join-Path $petDir $k
    Assert-True (Test-Path -LiteralPath $p) "missing asset $k"
    $s = Get-PngSize $p
    Assert-Eq "$($s.Width)x$($s.Height)" "$($expect[$k][0])x$($expect[$k][1])" "size mismatch $k"
  }
}

Test-Case 'holiday theme date rules (default / Christmas / Halloween / Lunar New Year)' {
  $defs = Get-FunctionText 'Get-HolidayTheme'
  Invoke-Expression $defs
  $cases = @{
    '2026-12-17' = 'default'; '2026-12-18' = 'christmas'; '2026-12-27' = 'christmas'; '2026-12-28' = 'default'
    '2026-10-24' = 'default'; '2026-10-25' = 'halloween'; '2026-11-02' = 'halloween'; '2026-11-03' = 'default'
    '2027-02-06' = 'lunar_new_year'; '2027-02-20' = 'lunar_new_year'; '2027-02-21' = 'default'
  }
  foreach ($d in $cases.Keys) {
    $dt = [datetime]::ParseExact($d, 'yyyy-MM-dd', $null)
    Assert-Eq (Get-HolidayTheme $dt) $cases[$d] "theme for $d"
  }
}

Test-Case 'hat hash covers 9 styles (8 hats + none) deterministically' {
  Invoke-Expression (Get-FunctionText 'Get-HatIndex')
  $seen = New-Object 'bool[]' 9
  for ($i = 0; $i -lt 400; $i++) {
    $id = "session-demo-$i"
    $a = Get-HatIndex $id
    $b = Get-HatIndex $id
    Assert-Eq $a $b "hat hash not deterministic for $id"
    Assert-True ($a -ge 0 -and $a -le 8) "hat index out of range: $a"
    $seen[$a] = $true
  }
  for ($i = 0; $i -lt 9; $i++) { Assert-True $seen[$i] "hat style $i never produced" }
  $names = Get-ScriptLiteral 'HatNames'
  Assert-Eq $names.Count 9 'HatNames length'
  Assert-Eq $names[8] 'none' 'ninth hat style must be none (bare-headed)'
}

Test-Case 'per-frame hat-follow delta counts match every animation' {
  $anims = Get-ScriptLiteral 'Animations'
  $deltas = Get-ScriptLiteral 'HatFrameDeltas'
  $offsets = Get-ScriptLiteral 'HatOffsets'
  Assert-Eq $deltas.Count $anims.Count 'delta table keys'
  foreach ($name in $anims.Keys) {
    Assert-True ($deltas.ContainsKey($name)) "missing deltas for $name"
    Assert-True ($offsets.ContainsKey($name)) "missing hat offset for $name"
    Assert-Eq $deltas[$name].Count $anims[$name].frames "delta count for $name"
  }
}

Test-Case 'sub-whales: no napping state, close offsets, 900ms exit configured' {
  $sub = Get-ScriptLiteral 'SubAnims'
  Assert-True ($sub.ContainsKey('typing')) 'typing animation missing'
  Assert-True ($sub.ContainsKey('waiting_approval')) 'waiting_approval animation missing'
  Assert-True (-not $sub.ContainsKey('done')) 'done napping animation must not be active'
  $offs = Get-ScriptLiteral 'SubFloorOffsets'
  Assert-Eq $offs.Count 4 'floor offset count'
  foreach ($o in $offs) {
    Assert-True ([Math]::Abs([double]$o.x) -le 60) "sub-whale x offset too far: $($o.x)"
    Assert-True ([double]$o.y -le 50) "sub-whale y offset too far: $($o.y)"
  }
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($text -match 'SubLeaveMs\s*=\s*900\.0') 'exit duration 900ms missing'
  Assert-True ($text -match 'SubExitX\s*=\s*470\.0') 'exit point X missing'
}

Test-Case 'window: per-pixel alpha layered window, no SetWindowRgn clipping; exit sprites face travel direction' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($text -match '\$window\.AllowsTransparency\s*=\s*\$true') 'AllowsTransparency must be true'
  Assert-True ($text -match '\$window\.Background\s*=\s*\[System\.Windows\.Media\.Brushes\]::Transparent') 'window background must be transparent'
  Assert-True ($text -notmatch 'try \{ Apply-OfficeRegion \}') 'SetWindowRgn-based Apply-OfficeRegion must not be called'
  Assert-True ($text -match 'SubExitLeft -lt \[double\]\$script:SubBaseLeft\[\$slotKey\]') 'exit flip check missing'
  Assert-True ($text -match '\$subImg\.RenderTransform = \$script:FlipX') 'exit sprites must mirror when running left'
}

Test-Case 'seat logic: 7 active sessions -> 6 seated, 7th waits; freed seat is handed over only after exit finishes' {
  Invoke-Expression ((Get-FunctionText 'Get-PreferredSeat') + "`n" + (Get-FunctionText 'Reconcile-Seats'))
  $ids = @('s0', 's1', 's2', 's3', 's4', 's5', 's6')
  $seats = Reconcile-Seats $null $ids $false 1000.0
  Assert-Eq $seats.Count 6 'seat count'
  $seated = @($seats | Where-Object { $_ } | ForEach-Object { $_.id } | Sort-Object)
  Assert-Eq ($seated -join ',') (($ids[0..5] | Sort-Object) -join ',') 'first six active sessions occupy six seats'
  Assert-True (-not ($seated -contains 's6')) 'seventh active session must wait'
  $seats2 = Reconcile-Seats $seats $ids $true 1100.0
  Assert-Eq (@($seats2 | Where-Object { $_ -and $_.phase -eq 'at' }).Count) 6 'waiting seventh must not disturb six active seats'
  Assert-Eq (@($seats2 | Where-Object { $_ -and $_.id -eq 's6' }).Count) 0 'seventh still waits while six are active'

  # Without a waiter, an idle session lingers briefly...
  $seatsNoWait = Reconcile-Seats $seats2 $ids[1..5] $true 1500.0
  $s0Linger = @($seatsNoWait | Where-Object { $_ -and $_.id -eq 's0' })[0]
  Assert-Eq $s0Linger.phase 'linger' 'idle seat lingers when no one is waiting'

  # ...but with the seventh active waiter, the just-idled seat leaves immediately.
  $active = @($ids[1..6])
  $seats3 = Reconcile-Seats $seats2 $active $true 2000.0
  $s0Leaving = @($seats3 | Where-Object { $_ -and $_.id -eq 's0' })[0]
  Assert-Eq $s0Leaving.phase 'out' 'idle seat should head out when a seventh active session waits'
  Assert-Eq (@($seats3 | Where-Object { $_ -and $_.id -eq 's6' }).Count) 0 'seventh waits during the exit walk'
  Assert-Eq (@($seats3 | Where-Object { $_ -and $_.id -ne 's0' -and $_.phase -eq 'at' }).Count) 5 'other five keep their seats'

  # After the exit completes, the seventh takes the freed seat and walks in.
  for ($k = 0; $k -lt 6; $k++) { if ($seats3[$k] -and $seats3[$k].id -eq 's0') { $seats3[$k] = $null } }
  $seats4 = Reconcile-Seats $seats3 $active $true 3000.0
  $s6Seat = @($seats4 | Where-Object { $_ -and $_.id -eq 's6' })
  Assert-Eq $s6Seat.Count 1 'seventh should enter after seat frees'
  Assert-Eq $s6Seat[0].phase 'in' 'seventh enters with walk-in animation'
  for ($k = 0; $k -lt 6; $k++) {
    if ($seats2[$k].id -ne 's0') { Assert-Eq $seats4[$k].id $seats2[$k].id "seated session should not move (seat $k)" }
  }
}

# ---------------------------------------------------------------------------
# End-to-end pet renders (fixed test clock, temporary state files)
# ---------------------------------------------------------------------------
$tmpRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('dsh-whale-tests-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmpRoot | Out-Null
$lad = Join-Path $tmpRoot 'lad'
$themeDir = Join-Path $lad 'dsh-whale-pet'
New-Item -ItemType Directory -Force -Path $themeDir | Out-Null
[System.IO.File]::WriteAllText((Join-Path $themeDir 'theme.txt'), 'default', [System.Text.Encoding]::UTF8)
$oldLad = $env:LOCALAPPDATA

function Save-State([string]$name, $subagents) {
  $parent = @{ id = 'session-demo-parent'; title = 'Sub-agent demo parent'; state = 'running'; updatedAt = 100; subagents = @($subagents) }
  $other = @{ id = 'session-demo-idle'; title = 'Idle demo'; state = 'idle'; updatedAt = 50 }
  $state = @{ instanceId = 'test-instance'; hostPid = 20724; inputFocused = $false; sessions = @($parent, $other) }
  $file = Join-Path $tmpRoot "$name.json"
  [System.IO.File]::WriteAllText($file, ($state | ConvertTo-Json -Depth 8), [System.Text.Encoding]::UTF8)
  return $file
}
function Invoke-PetRender([string]$stateFile, [string]$outName, [double]$nowMs, [double]$leaveAtMs = -1.0) {
  $out = Join-Path $tmpRoot $outName
  $log = Join-Path $tmpRoot ($outName + '.log')
  $a = @('-NoLogo', '-NoProfile', '-STA', '-ExecutionPolicy', 'Bypass', '-File', $petc,
    '-StateFile', $stateFile, '-BridgeUrl', 'http://127.0.0.1:39599', '-InstanceId', 'test-instance',
    '-HostPid', '20724', '-AssetsDir', $petDir, '-LogFile', $log, '-DebugRenderPath', $out, '-DebugNowMs', "$nowMs")
  if ($leaveAtMs -ge 0.0) { $a += @('-DebugLeaveAtMs', "$leaveAtMs") }
  & powershell.exe @a | Out-Null
  if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $out)) {
    $tail = if (Test-Path $log) { ([System.IO.File]::ReadAllText($log, [System.Text.Encoding]::UTF8) -split "`n" | Select-Object -Last 6) -join ' | ' } else { 'no log' }
    throw "pet render failed exit=$LASTEXITCODE out=$out log=$tail"
  }
  $sz = Get-PngSize $out
  Assert-Eq "$($sz.Width)x$($sz.Height)" '940x688' "render size $outName"
  return $out
}

try {
  $env:LOCALAPPDATA = $lad
  $stateActive = Save-State 'active' @(@{ id = 'kid-a'; state = 'typing' }, @{ id = 'kid-b'; state = 'waiting_approval' }, @{ id = 'kid-c'; state = 'typing' })
  $stateNone = Save-State 'none' @()
  $stateDone = Save-State 'done' @(@{ id = 'kid-a'; state = 'done' })

  $active5000 = Invoke-PetRender $stateActive 'active-5000.png' 5000
  $none5000 = Invoke-PetRender $stateNone 'none-5000.png' 5000
  $none5450 = Invoke-PetRender $stateNone 'none-5450.png' 5450
  $none5950 = Invoke-PetRender $stateNone 'none-5950.png' 5950
  $done5000 = Invoke-PetRender $stateDone 'done-5000.png' 5000
  $leave0 = Invoke-PetRender $stateActive 'leave-0.png' 5000 0
  $leave450 = Invoke-PetRender $stateActive 'leave-450.png' 5000 450
  $leave950 = Invoke-PetRender $stateActive 'leave-950.png' 5000 950

  Test-Case 'render: active sub-agents draw baby whales around parent' {
    $d = [WhaleImgDiff]::DiffPixels($active5000, $none5000)
    Assert-True ($d -gt 200) "active should differ from no-sub baseline by many pixels (diff=$d)"
  }

  Test-Case 'render: a stale done state is never shown as napping' {
    $d = [WhaleImgDiff]::DiffPixels($done5000, $none5000)
    Assert-Eq $d 0 'done state should render identically to no-sub baseline'
  }

  Test-Case 'render: finished sub-agents scurry away (visible mid-exit, gone after 900ms)' {
    $d0 = [WhaleImgDiff]::DiffPixels($leave0, $none5000)
    Assert-True ($d0 -gt 200) "at t=0 they should still be visible (diff=$d0)"
    $d450 = [WhaleImgDiff]::DiffPixels($leave450, $none5450)
    Assert-True ($d450 -gt 30) "at t=450ms the moving baby whales should still be visible (diff=$d450)"
    $d950 = [WhaleImgDiff]::DiffPixels($leave950, $none5950)
    Assert-Eq $d950 0 'at t=950ms all finished sub-whales must be gone'
  }

  Test-Case 'render: after all sub-agents complete the parent scene equals no-sub baseline' {
    # leave-950 is the same state/time as none-5950 once the exit completes.
    $d = [WhaleImgDiff]::DiffPixels($leave950, $none5950)
    Assert-Eq $d 0 'final scene should match the no-sub baseline'
  }
} finally {
  $env:LOCALAPPDATA = $oldLad
  if ($tmpRoot -like '*dsh-whale-tests-*' -and (Test-Path -LiteralPath $tmpRoot)) {
    try { Remove-Item -LiteralPath $tmpRoot -Recurse -Force -ErrorAction SilentlyContinue } catch { }
  }
}

Write-Host ""
Write-Host "pet-tests: passed=$($script:Passed) failed=$($script:Failed)"
if ($script:Failed -gt 0) { exit 1 }
