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

Test-Case 'v3.0 asset files and dimensions are intact (7 cutouts, 8 props, 11-hat sheet)' {
  $expect = @{
    'whale_spritesheet.png' = @(240, 240); 'empty_chair.png' = @(40, 40)
  'hats_spritesheet.png' = @(440, 40); 'sub_whale_spritesheet.png' = @(112, 96); 'whale_idle_spritesheet.png' = @(160, 120)
  'whale_idle_extra_spritesheet.png' = @(160, 160); 'whale_seated_fidget_spritesheet.png' = @(160, 120)
  'effects_extra_spritesheet.png' = @(128, 16); 'office_ambient_extras.png' = @(64, 16)
    'effects_spritesheet.png' = @(64, 16); 'screen_overlays.png' = @(320, 270); 'door_anim.png' = @(720, 320)
    'office_bg_cutout.png' = @(940, 688); 'office_bg_christmas_cutout.png' = @(940, 688)
    'office_bg_lunar_new_year_cutout.png' = @(940, 688); 'office_bg_halloween_cutout.png' = @(940, 688)
    'office_bg_mid_autumn_cutout.png' = @(940, 688); 'office_bg_valentine_cutout.png' = @(940, 688)
    'office_bg_sakura_spring_cutout.png' = @(940, 688)
    'props\prop_water_cooler.png' = @(36, 52); 'props\prop_coffee_machine.png' = @(42, 52)
    'props\prop_christmas_tree.png' = @(38, 50); 'props\prop_kumquat_tree.png' = @(34, 46)
    'props\prop_jack_o_lantern.png' = @(34, 34); 'props\prop_mooncakes_table.png' = @(40, 38)
    'props\prop_rose_bouquet.png' = @(34, 42); 'props\prop_sakura_bonsai.png' = @(38, 46)
  }
  foreach ($k in $expect.Keys) {
    $p = Join-Path $petDir $k
    Assert-True (Test-Path -LiteralPath $p) "missing asset $k"
    $s = Get-PngSize $p
    Assert-Eq "$($s.Width)x$($s.Height)" "$($expect[$k][0])x$($expect[$k][1])" "size mismatch $k"
  }
}

Test-Case 'holiday theme date rules (7 themes: default / Christmas / Halloween / Lunar New Year / Mid-Autumn / Valentine / Sakura)' {
  $defs = Get-FunctionText 'Get-HolidayTheme'
  Invoke-Expression $defs
  $cases = @{
    '2026-12-17' = 'default'; '2026-12-18' = 'christmas'; '2026-12-27' = 'christmas'; '2026-12-28' = 'default'
    '2026-10-24' = 'default'; '2026-10-25' = 'halloween'; '2026-11-02' = 'halloween'; '2026-11-03' = 'default'
    '2027-02-06' = 'lunar_new_year'; '2027-02-20' = 'lunar_new_year'; '2027-02-21' = 'default'
    '2026-09-21' = 'default'; '2026-09-22' = 'mid_autumn'; '2026-09-28' = 'mid_autumn'; '2026-09-29' = 'default'
    '2027-02-11' = 'lunar_new_year'; '2027-02-12' = 'valentine'; '2027-02-16' = 'valentine'; '2027-02-17' = 'lunar_new_year'
    '2026-02-14' = 'valentine'; '2026-02-15' = 'valentine'; '2026-02-17' = 'lunar_new_year'
    '2026-03-19' = 'default'; '2026-03-20' = 'sakura_spring'; '2026-04-15' = 'sakura_spring'; '2026-04-16' = 'default'
  }
  foreach ($d in $cases.Keys) {
    $dt = [datetime]::ParseExact($d, 'yyyy-MM-dd', $null)
    Assert-Eq (Get-HolidayTheme $dt) $cases[$d] "theme for $d"
  }
}

Test-Case 'hat hash covers 12 styles (11 hats from v3.0 + none) deterministically' {
  Invoke-Expression (Get-FunctionText 'Get-HatIndex')
  $seen = New-Object 'bool[]' 12
  for ($i = 0; $i -lt 400; $i++) {
    $id = "session-demo-$i"
    $a = Get-HatIndex $id
    $b = Get-HatIndex $id
    Assert-Eq $a $b "hat hash not deterministic for $id"
    Assert-True ($a -ge 0 -and $a -le 11) "hat index out of range: $a"
    $seen[$a] = $true
  }
  for ($i = 0; $i -lt 12; $i++) { Assert-True $seen[$i] "hat style $i never produced" }
  $names = Get-ScriptLiteral 'HatNames'
  Assert-Eq $names.Count 12 'HatNames length'
  Assert-Eq $names[8] 'rabbit_ears' 'ninth hat frame should be rabbit ears'
  Assert-Eq $names[9] 'heart_band' 'tenth hat frame should be heart band'
  Assert-Eq $names[10] 'sakura_pin' 'eleventh hat frame should be sakura pin'
  Assert-Eq $names[11] 'none' 'twelfth hat style must stay none (bare-headed)'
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

Test-Case 'sub-whales: v2.1 enter/typing/done/waiting/exit lifecycle configured' {
  $sub = Get-ScriptLiteral 'SubAnims'
  Assert-True ($sub.ContainsKey('enter_run')) 'enter_run animation missing'
  Assert-True ($sub.ContainsKey('typing')) 'typing animation missing'
  Assert-True ($sub.ContainsKey('done')) 'brief done animation missing'
  Assert-True ($sub.ContainsKey('waiting_approval')) 'waiting_approval animation missing'
  Assert-True ($sub.ContainsKey('exit_run')) 'exit_run animation missing'
  Assert-Eq ($sub['enter_run'].row) 0 'enter_run row'
  Assert-Eq ($sub['typing'].row) 1 'typing row'
  Assert-Eq ($sub['done'].row) 2 'done row'
  Assert-Eq ($sub['waiting_approval'].row) 2 'waiting_approval row'
  Assert-Eq ($sub['waiting_approval'].col_start) 2 'waiting_approval col_start'
  Assert-Eq ($sub['exit_run'].row) 3 'exit_run row'
  $offs = Get-ScriptLiteral 'SubFloorOffsets'
  Assert-Eq $offs.Count 4 'floor offset count'
  foreach ($o in $offs) {
    Assert-True ([Math]::Abs([double]$o.x) -le 60) "sub-whale x offset too far: $($o.x)"
    Assert-True ([double]$o.y -le 50) "sub-whale y offset too far: $($o.y)"
  }
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($text -match 'SubDoneMs\s*=\s*1500\.0') 'brief done duration missing'
  Assert-True ($text -match 'SubEnterSpeed\s*=\s*280\.0') 'enter speed missing'
  Assert-True ($text -match 'SubExitSpeed\s*=\s*180\.0') 'exit speed missing'
  Assert-True ($text -match 'SubEntranceX\s*=\s*455\.0') 'door entrance X missing'
  Assert-True ($text -match 'SubEntranceY\s*=\s*360\.0') 'door entrance Y missing'
}

Test-Case 'window: per-pixel alpha layered window, no SetWindowRgn clipping; exit sprites face travel direction' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($text -match '\$window\.AllowsTransparency\s*=\s*\$true') 'AllowsTransparency must be true'
  Assert-True ($text -match '\$window\.Background\s*=\s*\[System\.Windows\.Media\.Brushes\]::Transparent') 'window background must be transparent'
  Assert-True ($text -notmatch 'try \{ Apply-OfficeRegion \}') 'SetWindowRgn-based Apply-OfficeRegion must not be called'
  Assert-True ($text -match 'slot\.toX -lt \[double\]\$slot\.fromX') 'direction flip check missing'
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

Test-Case 'v2.1 idle personalities cover 4 types and idle animations/POIs are configured' {
  Invoke-Expression ((Get-FunctionText 'Get-StringHashUInt32') + "`n" + (Get-FunctionText 'Get-IdlePersonality'))
  $seen = @{}
  foreach ($sid in @('idle-demo-0', 'idle-demo-1', 'idle-demo-7', 'idle-demo-13')) {
    $p = Get-IdlePersonality $sid
    $seen[$p] = $true
  }
  Assert-True ($seen.ContainsKey('explorer')) 'explorer personality missing'
  Assert-True ($seen.ContainsKey('hydrator')) 'hydrator personality missing'
  Assert-True ($seen.ContainsKey('sleeper')) 'sleeper personality missing'
  Assert-True ($seen.ContainsKey('homebody')) 'homebody personality missing'
  $ia = Get-ScriptLiteral 'IdleAnims'
  Assert-Eq $ia['walk_idle'].row 0 'walk_idle row'
  Assert-Eq $ia['drink_water'].row 1 'drink_water row'
  Assert-Eq $ia['nap_lounge'].row 2 'nap_lounge row'
  Assert-True ((Get-ScriptLiteral 'WanderWaypoints').Count -ge 6) 'wander waypoints'
  Assert-True ((Get-ScriptLiteral 'NapSpots').Count -ge 3) 'nap spots'
  $wc = Get-ScriptLiteral 'WaterCoolerStand'
  Assert-Eq "$($wc.x),$($wc.y)" '1071,511' 'water cooler stand (front of cooler, on floor below holiday tree)'
  $routesFile = Join-Path $petDir 'idle_routes.json'
  Assert-True (Test-Path -LiteralPath $routesFile) 'idle_routes.json missing'
  $routesDoc = Get-Content -Raw -LiteralPath $routesFile -Encoding UTF8 | ConvertFrom-Json
  Assert-Eq $routesDoc.version '3.3' 'idle network version'
  Assert-Eq (@($routesDoc.nodes.PSObject.Properties)).Count 27 'idle network node count'
  $nodeNames = @($routesDoc.nodes.PSObject.Properties.Name)
  foreach ($nk in @('s0','s1','s2','s3','s4','s5','water','nap0','nap1','nap2','loop0','loop1','loop9','door','visit0','visit1','visit2','visit3','visit4','visit5')) {
    Assert-True ($nodeNames -contains $nk) "missing idle network node $nk"
  }
  Assert-Eq (@($routesDoc.loopKeys)).Count 10 'wander loop node keys'
  Assert-Eq (@($routesDoc.napKeys)).Count 3 'nap node keys'
  Assert-Eq "$(@($routesDoc.nodes.water)[0]),$(@($routesDoc.nodes.water)[1])" '1071,511' 'water node coordinates'
  Assert-Eq "$(@($routesDoc.nodes.visit5)[0]),$(@($routesDoc.nodes.visit5)[1])" '587,631' 'visit5 stands beside desk 5'
  foreach ($fromProp in $routesDoc.routes.PSObject.Properties) {
    $destNames = @($fromProp.Value.PSObject.Properties.Name)
    Assert-Eq $destNames.Count 27 "node $($fromProp.Name) should connect all 27 nodes"
    foreach ($toKey in $nodeNames) { Assert-True ($destNames -contains $toKey) "route missing $($fromProp.Name) -> $toKey" }
    foreach ($toProp in $fromProp.Value.PSObject.Properties) {
      $rPath = @($toProp.Value); Assert-True ($rPath.Count -ge 1) "empty route $($fromProp.Name) -> $($toProp.Name)"
      $endPt = @($rPath[$rPath.Count - 1]); $wantPt = @($routesDoc.nodes.($toProp.Name))
      Assert-True ([Math]::Abs([double]$endPt[0] - [double]$wantPt[0]) -le 2 -and [Math]::Abs([double]$endPt[1] - [double]$wantPt[1]) -le 2) "route $($fromProp.Name) -> $($toProp.Name) does not end at target node"
    }
  }
  $fontFile = Join-Path $petDir 'fonts\fusion-pixel-12px-proportional-sc.ttf'
  Assert-True (Test-Path -LiteralPath $fontFile) 'bundled pixel font missing'
  $fontBytes = [System.IO.File]::ReadAllBytes($fontFile)
  Assert-True ($fontBytes.Length -gt 1000000) 'pixel font unexpectedly small'
  Assert-True ($fontBytes[0] -eq 0 -and $fontBytes[1] -eq 1 -and $fontBytes[2] -eq 0 -and $fontBytes[3] -eq 0) 'pixel font is not a TrueType font'
  Assert-True (Test-Path -LiteralPath (Join-Path $petDir 'fonts\OFL-Fusion-Pixel.txt')) 'OFL font license missing'
  $petText = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($petText -match 'Fusion Pixel 12px Proportional zh_hans') 'pixel font family not referenced'
  Assert-True ($petText -match 'function Set-PetTooltip') 'pixel-font tooltip helper missing'
  Assert-True ($petText -match '\$menu\.FontFamily = \$script:UiFont') 'context menu pixel font not applied'
  Assert-True ($petText -match 'function Get-IdleRoll') 'personality-weighted idle roll helper missing'
  Assert-True ($petText -match 'function Start-IdleNextDecision') 'chained idle decisions missing'
  Assert-True ($petText -match 'IdleNetwork') 'idle network not used by trips'
}

Test-Case 'v2.1 eviction priority: away > cooldown linger > slacking; running seats are never evicted' {
  Invoke-Expression ((Get-FunctionText 'Get-PreferredSeat') + "`n" + (Get-FunctionText 'Reconcile-Seats'))
  $ids = @('e0', 'e1', 'e2', 'e3', 'e4', 'e5')
  $seats = Reconcile-Seats $null $ids $false 1000.0

  # away seat + linger seat + slacking seat + 3 at seats, seventh active waits.
  $prev = @()
  for ($k = 0; $k -lt 6; $k++) { $prev += @{ id = $seats[$k].id; phase = 'at' } }
  $prev[0] = @{ id = $seats[0].id; phase = 'away' }
  $prev[1] = @{ id = $seats[1].id; phase = 'linger'; since = 500.0 }
  $states = @{}
  $states[$seats[2].id] = 'done'
  $states['new7'] = 'running'
  $active = @('new7')
  for ($k = 2; $k -lt 6; $k++) { $active += $seats[$k].id }
  $re = Reconcile-Seats $prev $active $true 2000.0 $states
  Assert-Eq $re[0].phase 'out' 'away idle whale must be evicted first'
  Assert-Eq $re[1].phase 'linger' 'cooldown seat must stay while away exists'
  Assert-Eq $re[2].phase 'at' 'slacking seat must stay while away exists'

  # no away: cooldown linger is evicted before slacking.
  $prev2 = @()
  for ($k = 0; $k -lt 6; $k++) { $prev2 += @{ id = $seats[$k].id; phase = 'at' } }
  $prev2[1] = @{ id = $seats[1].id; phase = 'linger'; since = 600.0 }
  $active2 = @('new7')
  for ($k = 2; $k -lt 6; $k++) { $active2 += $seats[$k].id }
  $re2 = Reconcile-Seats $prev2 $active2 $true 3000.0 $states
  Assert-Eq $re2[1].phase 'out' 'cooldown linger must be evicted next'
  Assert-Eq $re2[2].phase 'at' 'slacking seat must stay while linger exists'

  # only slacking left: it is evicted for the seventh working session.
  $prev3 = @()
  for ($k = 0; $k -lt 6; $k++) { $prev3 += @{ id = $seats[$k].id; phase = 'at' } }
  $states3 = @{}
  $states3[$seats[2].id] = 'done'
  $states3['new7'] = 'running'
  $active3 = @('new7') + $ids
  $re3 = Reconcile-Seats $prev3 $active3 $true 4000.0 $states3
  Assert-Eq $re3[2].phase 'out' 'slacking done-unread seat must be evicted when no away/linger exists'
  Assert-Eq (@($re3 | Where-Object { $_ -and $_.id -eq 'new7' }).Count) 0 'seventh enters only after eviction completes'

  # all six running: no eviction, seventh keeps waiting.
  $states4 = @{ new7 = 'running' }
  foreach ($id in $ids) { $states4[$id] = 'running' }
  $re4 = Reconcile-Seats $prev3 $active3 $true 5000.0 $states4
  Assert-Eq (@($re4 | Where-Object { $_ -and $_.phase -eq 'out' }).Count) 0 'running seats must never be evicted'
  Assert-Eq (@($re4 | Where-Object { $_ -and $_.id -eq 'new7' }).Count) 0 'seventh waits when all six are running'
}

Test-Case 'v0.1.7: single-star theme menu, tray reopen entry, shortest-floor idle return shortcuts' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  Assert-True ($text -match '\$entry\.item\.Header = \$mark \+ \[string\]\$entry\.label') 'theme menu should use a single header marker'
  Assert-True ($text -notmatch 'IsCheckable\s*=\s*\$true') 'check-box column should be gone (it rendered every row checked)'
  Assert-True ($text -notmatch 'foreach \(\$themeChoice\b') 'loop variable must not alias case-insensitive $script:ThemeChoice'
  Assert-True ($text -match 'foreach \(\$choiceKey in') 'theme menu should iterate a non-aliasing key name'
  Assert-True ($text -match '收起桌宠（托盘）') 'menu should tuck the pet to tray'
  Assert-True ($text -match 'NotifyIcon') 'NotifyIcon tray setup missing'
  Assert-True ($text -match 'function Hide-PetToTray' -and $text -match 'function Show-PetFromTray') 'tray show/hide functions missing'
  Assert-True ($text -match 'function Remove-TrayIcon') 'tray cleanup missing'
  Assert-True (Test-Path -LiteralPath (Join-Path $petDir 'whale-tray.ico')) 'tray icon asset missing'
  Assert-True ($text -match 'function Get-RouteForwardSegment') 'along-route partial segment helper missing'
  Assert-True ($text -match 'function Start-IdleReturn') 'idle return function missing'
  Assert-True ($text -notmatch 'returnSamples') 'old reverse-route samples should be gone'
  Assert-True ($text -match '\$routeA = Get-IdleRoutePoints \$startNode \$goal') 'return should compare back-to-start network route'
  Assert-True ($text -match '\$routeB = Get-IdleRoutePoints \$destNode \$goal') 'return should compare forward-to-destination network route'
  Assert-True (Test-Path -LiteralPath (Join-Path $petDir 'menu-template.xaml')) 'compact menu template missing'
  $menuXaml = Get-Content -Raw -LiteralPath (Join-Path $petDir 'menu-template.xaml') -Encoding UTF8
  Assert-True ($menuXaml -match 'PART_Popup' -and $menuXaml -match 'ContentSource="Header"') 'menu template must keep header + submenu popup'
  Assert-True ($menuXaml -match '<Border x:Name="RootBorder"[^>]*BorderThickness="0"') 'menu row border should not draw a stray line'
  Assert-True (Test-Path -LiteralPath (Join-Path $petDir 'context-menu-template.xaml')) 'flat context menu template missing'
  $ctxXaml = Get-Content -Raw -LiteralPath (Join-Path $petDir 'context-menu-template.xaml') -Encoding UTF8
  Assert-True ($ctxXaml -match '<ItemsPresenter' -and $ctxXaml -notmatch 'Separator') 'context template should be a bare ItemsPresenter'
  Assert-True ($text -match 'flat context menu template ready') 'context template not loaded'
  Assert-True ($text -match '\$menu\.Template = \$script:ContextMenuTemplate') 'context menu not using flat template'
  Assert-True ($text -notmatch 'System\.Windows\.Controls\.Separator') 'default separator should be removed from the menu'
  Assert-True ($text -match '\$menuTheme\.Template = \$script:MenuTemplate') 'theme submenu header not using compact template'
  Assert-True ($text -match '\$themeItem\.Template = \$script:MenuTemplate') 'theme items not using compact template'
}

Test-Case 'v0.3.0: personality-weighted chained idle loops, finite patience and coworker chat bubbles' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  foreach ($fn in @('Get-IdleRoll', 'Select-IdleActivity', 'Get-IdleWanderNode', 'Set-IdleWalkTo', 'Enter-IdleStay', 'Start-IdleNextDecision', 'Update-IdleChatBubble', 'Hide-IdleChatBubble')) {
    Assert-True ($text -match ('function ' + $fn)) "idle function $fn missing"
  }
  Assert-True ($text -match 'weights = @\{ wander = 0\.52; drink_water = 0\.17; nap_lounge = 0\.12; chat = 0\.19 \}') 'explorer weights missing chat'
  Assert-True ($text -match 'weights = @\{ wander = 0\.28; drink_water = 0\.44; nap_lounge = 0\.10; chat = 0\.18 \}') 'hydrator weights missing'
  Assert-True ($text -match 'weights = @\{ wander = 0\.22; drink_water = 0\.20; nap_lounge = 0\.44; chat = 0\.14 \}') 'sleeper weights missing'
  Assert-True ($text -match 'weights = @\{ wander = 0\.28; drink_water = 0\.24; nap_lounge = 0\.32; chat = 0\.16 \}') 'homebody weights missing'
  Assert-True ($text -match '你在干嘛呢？' -and $text -match '忙着呢，别吵' -and $text -match '等会吃啥？') 'chat lines missing'
  Assert-True ($text -match 'Set-IdleWalkTo \$trip \(\[string\]\$net\.doorKey\) ''leave'' \$now') 'budget leave routing missing'
  Assert-True ($text -match '\$trip\.budgetMs' -and $text -match '\$trip\.tripStartAt') 'finite idle budget missing'
  Assert-True ($text -match 'visit\$targetSeatIdx' -or $text -match 'visit\$targetSeat') 'chat should walk to a visitor spot beside the target desk'
  Assert-True ($text -match 'SetZIndex\(\$chatHost, 1600\)') 'chat bubble layer missing'
  Assert-True ($text -match 'M 0,0 L 5,6 L 10,0 Z') 'chat bubble pointing tail missing'
  Assert-True ($text -match '\$chatHost\.Children\.Add\(\$chatTail\)') 'chat bubble tail not attached under the bubble'
  Assert-True ($text -match 'chatTargetSeat' -and $text -match 'Update-IdleChatBubble') 'chat tracking missing'

  # Deterministic, session-bound weighted rolls: every personality can do all
  # four things, but its favourite dominates over 120 serials.
  Invoke-Expression ((Get-FunctionText 'Get-StringHashUInt32') + "`n" + (Get-FunctionText 'Get-IdleRoll') + "`n" + (Get-FunctionText 'Select-IdleActivity'))
  $script:IdlePersonas = Get-ScriptLiteral 'IdlePersonas'
  foreach ($personaKey in @('explorer', 'hydrator', 'sleeper', 'homebody')) {
    $counts = @{ wander = 0; drink_water = 0; nap_lounge = 0; chat = 0 }
    for ($serial = 1; $serial -le 120; $serial++) {
      $trip = @{ sessionId = ('session-test-' + $personaKey); personality = $personaKey; serial = $serial; step = 0; lastActivity = '' }
      $act = Select-IdleActivity $trip
      $counts[$act] = [int]$counts[$act] + 1
    }
    $summary = ($counts | ConvertTo-Json -Compress)
    Assert-True ($counts.wander -gt 15 -and $counts.drink_water -gt 8 -and $counts.nap_lounge -gt 5 -and $counts.chat -gt 5) "all activities should appear for $personaKey ($summary)"
    if ($personaKey -eq 'explorer') { Assert-True ($counts.wander -gt $counts.chat) "explorer should prefer wandering ($summary)" }
    if ($personaKey -eq 'hydrator') { Assert-True ($counts.drink_water -gt $counts.wander) "hydrator should prefer drinking ($summary)" }
    if ($personaKey -eq 'sleeper') { Assert-True ($counts.nap_lounge -gt $counts.wander) "sleeper should prefer napping ($summary)" }
  }
  # Different trip serials give different pseudo-random sequences for the same
  # session; the same id+serial is reproducible (not time-dependent).
  $seqA = @(); $seqB = @(); $seqC = @()
  for ($k = 0; $k -lt 12; $k++) {
    $tA = @{ sessionId = 'session-seq'; personality = 'hydrator'; serial = 1; step = $k; lastActivity = '' }; $seqA += (Select-IdleActivity $tA)
    $tB = @{ sessionId = 'session-seq'; personality = 'hydrator'; serial = 2; step = $k; lastActivity = '' }; $seqB += (Select-IdleActivity $tB)
    $tC = @{ sessionId = 'session-seq'; personality = 'hydrator'; serial = 1; step = $k; lastActivity = '' }; $seqC += (Select-IdleActivity $tC)
  }
  Assert-Eq ($seqA -join ',') ($seqC -join ',') 'same id+serial+step should reproduce the same choice'
  Assert-True (($seqA -join ',') -ne ($seqB -join ',')) 'a new trip serial should vary the pseudo-random sequence'
  # Drinking/napping/chatting never immediately repeats while alternatives exist.
  $tripRepeat = @{ sessionId = 'session-repeat'; personality = 'hydrator'; serial = 9; step = 0; lastActivity = 'drink_water' }
  for ($k = 0; $k -lt 40; $k++) {
    $prevActivity = [string]$tripRepeat.lastActivity
    $act = Select-IdleActivity $tripRepeat
    if ($prevActivity -ne 'wander') { Assert-True ($act -ne $prevActivity) "non-wander activity repeated immediately: $prevActivity" }
    $tripRepeat.lastActivity = $act
  }
}

Test-Case 'v0.3.0 liveliness: energy/thirst drive choices, grounded shadows, nap/drink emotes and chat reply pose' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  foreach ($needle in @('function Set-IdleShadow', 'function Set-SubShadow', 'function Update-IdleEmote', 'function Hide-IdleEmote',
      'function Test-IdleChatTargetSpeaking', 'function Update-IdleNeeds', 'function Complete-IdleActivity',
      'chat_respond = @{ anim = ''seated_look_around''', '咕噜咕噜', 'Update-IdleNeeds $trip $now',
      'Complete-IdleActivity $trip', 'state = ''chat_respond''', '$script:WhaleShadows', '$script:SubShadows', '$script:IdleEmotes',
      '$busyTargets.ContainsKey($seatIdx)', '$stackCount * 118.0')) {
    Assert-True ($text.Contains($needle)) "liveliness piece missing: $needle"
  }
  Assert-True ($text -notmatch "Update-IdleEmote \$i \$trip \$now 'z z'") 'nap_lounge sprites already include zZ; do not overlay extra z z text'
  Invoke-Expression ((Get-FunctionText 'Get-StringHashUInt32') + "`n" + (Get-FunctionText 'Get-IdleRoll') + "`n" + (Get-FunctionText 'Select-IdleActivity') + "`n" + (Get-FunctionText 'Update-IdleNeeds') + "`n" + (Get-FunctionText 'Complete-IdleActivity'))
  $script:IdlePersonas = Get-ScriptLiteral 'IdlePersonas'
  function Get-ActivityCounts([string]$personality, [double]$energy, [double]$thirst) {
    $counts = @{ wander = 0; drink_water = 0; nap_lounge = 0; chat = 0 }
    for ($serial = 1; $serial -le 90; $serial++) {
      $trip = @{ sessionId = ('session-needs-' + $personality); personality = $personality; serial = $serial; step = 0; lastActivity = ''; energy = $energy; thirst = $thirst }
      $act = Select-IdleActivity $trip
      $counts[$act] = [int]$counts[$act] + 1
    }
    return $counts
  }
  $thirsty = Get-ActivityCounts 'explorer' 0.70 0.95
  $hydrated = Get-ActivityCounts 'explorer' 0.70 0.05
  Assert-True ($thirsty.drink_water -gt $hydrated.drink_water) "thirst should increase drinking ($($thirsty.drink_water) vs $($hydrated.drink_water))"
  $tired = Get-ActivityCounts 'sleeper' 0.05 0.40
  $rested = Get-ActivityCounts 'sleeper' 0.95 0.40
  Assert-True ($tired.nap_lounge -gt $rested.nap_lounge) "low energy should increase napping ($($tired.nap_lounge) vs $($rested.nap_lounge))"
  $lively = Get-ActivityCounts 'explorer' 0.95 0.25
  $flat = Get-ActivityCounts 'explorer' 0.10 0.95
  Assert-True ($lively.wander -gt $flat.wander) "high energy should increase wandering ($($lively.wander) vs $($flat.wander))"

  # Deterministic need drift and recovery hooks.
  $tripNeeds = @{ energy = 0.70; thirst = 0.40; needsAt = 1000.0 }
  Update-IdleNeeds $tripNeeds 11000.0
  Assert-True ([Math]::Abs([double]$tripNeeds.energy - 0.635) -lt 0.002) "energy should fall while walking ($($tripNeeds.energy))"
  Assert-True ([Math]::Abs([double]$tripNeeds.thirst - 0.475) -lt 0.002) "thirst should rise while walking ($($tripNeeds.thirst))"
  $tripNeeds.activity = 'drink_water'; $thirstBefore = [double]$tripNeeds.thirst; Complete-IdleActivity $tripNeeds
  Assert-True ([double]$tripNeeds.thirst -lt $thirstBefore * 0.3 -and [double]$tripNeeds.thirst -ge 0.05) 'drinking should quench thirst'
  $tripNeeds.energy = 0.20; $tripNeeds.activity = 'nap_lounge'; Complete-IdleActivity $tripNeeds
  Assert-True ([double]$tripNeeds.energy -ge 0.78 -and [double]$tripNeeds.energy -le 1.0) "napping should restore energy ($($tripNeeds.energy))"
  $tripNeeds.activity = 'chat'; $energyBeforeChat = [double]$tripNeeds.energy; Complete-IdleActivity $tripNeeds
  Assert-True ([double]$tripNeeds.energy -lt $energyBeforeChat) 'chatting should cost a tiny bit of energy'
}

Test-Case 'v2.2 expansion art: wake stretch, curious look, chat talk/listen, seated fidgets, extra emotes and ambient bubbles' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  $idleExtra = Get-ScriptLiteral 'IdleExtraAnims'
  Assert-Eq $idleExtra.Count 4 'idle extra rows'
  foreach ($k in @('wake_stretch', 'chat_talk', 'chat_listen', 'curious_look')) {
    Assert-True $idleExtra.ContainsKey($k) "missing idle extra anim $k"
    Assert-Eq $idleExtra[$k].frames 4 "idle extra frames for $k"
  }
  $fidget = Get-ScriptLiteral 'SeatedFidgetAnims'
  Assert-Eq $fidget.Count 3 'seated fidget rows'
  foreach ($k in @('seated_yawn_stretch', 'seated_sip_cup', 'seated_look_around')) {
    Assert-True $fidget.ContainsKey($k) "missing seated fidget anim $k"
    Assert-Eq $fidget[$k].frames 4 "seated fidget frames for $k"
  }
  $sv = Get-ScriptLiteral 'StateVisuals'
  Assert-Eq $sv['chat_respond'].anim 'seated_look_around' 'reply pose should use the new look-around row'
  Assert-Eq $sv['idle_yawn'].anim 'seated_yawn_stretch' 'idle yawn state missing'
  Assert-Eq $sv['idle_sip'].anim 'seated_sip_cup' 'idle sip state missing'
  $labels = Get-ScriptLiteral 'StatusLabels'
  Assert-Eq $labels['idle_yawn'] '打哈欠' 'idle yawn status label'
  Assert-Eq $labels['idle_sip'] '喝口水' 'idle sip status label'
  foreach ($needle in @(
      'whale_idle_extra_spritesheet.png', 'whale_seated_fidget_spritesheet.png', 'effects_extra_spritesheet.png', 'office_ambient_extras.png',
      '$script:IdleExtraAnims', '$script:SeatedFidgetAnims', '$script:IdleWakeMs', 'seated_look_around', 'seated_yawn_stretch', 'seated_sip_cup',
      'function Update-AmbientLife', 'Update-AmbientLife $now', '$script:EffectExtraFrames', '$script:AmbientFrames',
      '$script:ChatEmoteImgs', "angry_vein", "ellipsis", "heart", "sweat_drop", "question",
      "'wake_stretch'", "'curious_look'", 'chat_talk', 'chat_listen', "trip.mode = 'look'", "trip.mode = 'wake'",
      'idle_yawn', 'idle_sip', 'fidgetPhase', 'cooler_bubble', 'AmbientDustImgs')) {
    Assert-True ($text.Contains($needle)) "v2.4 expansion integration missing: $needle"
  }
  # Holiday backgrounds v2.4 moved the tree/potted kumquat to the far-left
  # corner, clearing the cooler corner; cutouts still use identical geometry.
  foreach ($bgName in @('office_bg_christmas_cutout.png', 'office_bg_lunar_new_year_cutout.png')) {
    $sz = Get-PngSize (Join-Path $petDir $bgName)
    Assert-Eq "$($sz.Width)x$($sz.Height)" '940x688' "refreshed holiday cutout size $bgName"
  }
  $libPngs = @(Get-ChildItem -LiteralPath (Join-Path $petDir '..\lib\assets') -Filter '*.png' -File)
  Assert-Eq $libPngs.Count 27 'lib/assets should expose 27 hashed PNGs (19 originals + 8 props)'
  Assert-True (@($libPngs | Where-Object { $_.Name -like 'whale_idle_extra_spritesheet-*' }).Count -eq 1) 'lib/assets missing idle extra sheet'
  Assert-True (@($libPngs | Where-Object { $_.Name -like 'whale_seated_fidget_spritesheet-*' }).Count -eq 1) 'lib/assets missing seated fidget sheet'
  Assert-True (@($libPngs | Where-Object { $_.Name -like 'effects_extra_spritesheet-*' }).Count -eq 1) 'lib/assets missing effects extra sheet'
  Assert-True (@($libPngs | Where-Object { $_.Name -like 'office_ambient_extras-*' }).Count -eq 1) 'lib/assets missing ambient extras'
  Assert-True (@($libPngs | Where-Object { $_.Name -eq 'hats_spritesheet-6244e5419928.png' }).Count -eq 1) 'lib/assets missing v3.0 11-hat sheet'
  foreach ($bg in @('office_bg-bdaeaad8d543.png', 'office_bg_christmas-8e651f64f634.png', 'office_bg_lunar_new_year-d7e839159e10.png', 'office_bg_halloween-1512fdf81d09.png', 'office_bg_mid_autumn-2e6b219e2b13.png', 'office_bg_valentine-b204a02b2849.png', 'office_bg_sakura_spring-3e2fbe2370c9.png')) {
    Assert-True (@($libPngs | Where-Object { $_.Name -eq $bg }).Count -eq 1) "lib/assets missing $bg"
  }
  foreach ($prop in @('prop_water_cooler-05efc3f634c9.png', 'prop_coffee_machine-b46705e277f1.png', 'prop_christmas_tree-c7f9ff492fec.png', 'prop_kumquat_tree-686bed403edb.png', 'prop_jack_o_lantern-f1daea87bafe.png', 'prop_mooncakes_table-df34f296ca86.png', 'prop_rose_bouquet-e1f68b42c6d0.png', 'prop_sakura_bonsai-84984a7eecd4.png')) {
    Assert-True (@($libPngs | Where-Object { $_.Name -eq $prop }).Count -eq 1) "lib/assets missing $prop"
  }
  Assert-True (-not (@($libPngs | Where-Object { $_.Name -like 'prop_water_cooler-*' -or $_.Name -like 'prop_coffee_machine-*' } | Where-Object { $_.Name -in @('prop_water_cooler-dffd3438fc0b.png', 'prop_coffee_machine-168fdc5f12f3.png') }))) 'stale v3.0 prop hashes still present'
}

Test-Case 'v0.4.1: hats follow off-duty whales, and idle departures open the sliding door near the doorway' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  $idleHatOffsets = Get-ScriptLiteral 'IdleHatOffsets'
  $idleHatDeltas = Get-ScriptLiteral 'IdleHatFrameDeltas'
  foreach ($animName in @('walk_idle', 'drink_water', 'nap_lounge', 'wake_stretch', 'chat_talk', 'chat_listen', 'curious_look')) {
    Assert-True ($idleHatOffsets.ContainsKey($animName)) "missing idle hat offset $animName"
    Assert-True ($idleHatDeltas.ContainsKey($animName)) "missing idle hat deltas $animName"
    Assert-Eq $idleHatOffsets[$animName].Count 2 "idle hat offset size $animName"
    Assert-Eq $idleHatDeltas[$animName].Count 4 "idle hat delta count $animName"
  }
  Assert-Eq $idleHatOffsets['nap_lounge'][1] 30 'sleeping hat must sit on the low lying head (no floating gap)'
  Assert-Eq $idleHatOffsets['wake_stretch'][1] 27 'wake frame-0 hat must sit on the low waking head'
  $idleRender = Get-FunctionText 'Render-IdleWhale'
  Assert-True ($idleRender.Contains('IdleHatOffsets[$animName]')) 'Render-IdleWhale must place the hat using idle offsets'
  Assert-True ($idleRender.Contains('IdleHatFrameDeltas[$animName][$idx]')) 'Render-IdleWhale must follow the head per frame'
  Assert-True ($idleRender.Contains('if ($flip) { $hatOffX = -$hatOffX }')) 'idle hat must mirror when walking left'
  Assert-True ($idleRender.Contains('$hatY = $pos.y + $bob + $hatOffY')) 'walking hat must share the 2.4px walk bob'
  Assert-True ($idleRender.Contains('$hatImg.Visibility = [System.Windows.Visibility]::Visible')) 'idle hat must be visible for hatted sessions'
  $sneakRender = Get-FunctionText 'Render-SneakOutAt'
  Assert-True ($sneakRender.Contains("HatOffsets['sneak_out']")) 'sneak-out should place the hat at the travel offset'
  Assert-True ($sneakRender.Contains('$hatImg.Opacity = $opacity')) 'sneak-out hat should fade with the whale'
  Assert-True ($sneakRender.Contains('$hatImg.Visibility = [System.Windows.Visibility]::Visible')) 'sneak-out hat must not be hidden'
  $doorRender = Get-FunctionText 'Update-DoorAnimation'
  Assert-True ($doorRender.Contains('$script:IdleTrips.Values')) 'door animation must watch idle excursions'
  Assert-True ($doorRender.Contains("[string]`$trip.mode -ne 'leave'")) 'door should open only for idle leave trips'
  Assert-True ($doorRender.Contains('-le 190.0')) 'door should start opening shortly before the doorway'
  $idleTripRender = Get-FunctionText 'Update-IdleTrip'
  Assert-True ($idleTripRender.Contains('$remainingPx -le 34.0')) 'departing whale should stay visible until the doorway'
  Assert-True (-not $idleTripRender.Contains('($p -lt 0.8)')) 'old mid-office vanishing fade should be gone'
}

Test-Case 'v0.4.3: 13 varied coworker dialogue groups with 4/6-line turns, per-line emote stickers and non-repeating choice' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  $scripts = Get-ScriptLiteral 'IdleChatScripts'
  Assert-True ($scripts.Count -ge 13) "expected at least 13 chat dialogue groups, got $($scripts.Count)"
  $allowedEmotes = @('ellipsis', 'angry_vein', 'question', 'sweat_drop', 'heart', 'sparkle', 'exclaim', 'water_drop')
  $seenKeys = @{}
  $sixLine = 0
  foreach ($sc in $scripts) {
    Assert-True (@(4, 6) -contains $sc.Count) "each dialogue should have 4 or 6 turns, got $($sc.Count)"
    if ($sc.Count -eq 6) { $sixLine++ }
    for ($li = 0; $li -lt $sc.Count; $li++) {
      $line = $sc[$li]
      $expectedWho = if (($li % 2) -eq 0) { 'visitor' } else { 'target' }
      Assert-Eq ([string]$line.who) $expectedWho "turn $li speaker in dialogue"
      Assert-True ([string]$line.text -and ([string]$line.text).Length -le 8) "bubble text must fit 96px: $($line.text)"
      Assert-True ($line.ContainsKey('emote')) "dialogue line missing emote: $($line.text)"
      Assert-True ($allowedEmotes -contains [string]$line.emote) "unknown emote $($line.emote) on $($line.text)"
    }
    $key = (@($sc | ForEach-Object { [string]$_.who + ':' + [string]$_.text }) -join '|')
    Assert-True (-not $seenKeys.ContainsKey($key)) "duplicate dialogue group: $key"
    $seenKeys[$key] = $true
  }
  Assert-True ($sixLine -ge 3) 'several dialogues should be 6-line mini-conversations'
  Assert-True ($text.Contains("`$line.ContainsKey('emote')")) 'chat stickers should use each line''s own emote'
  Assert-True ($text.Contains('lastChatScript')) 'keep track of the last dialogue group to avoid immediate repeats'
  Assert-True ($text.Contains('$chosenScript = ($chosenScript + 1) % $script:IdleChatScripts.Count')) 'next dialogue should advance when the hash would repeat the last group'
  foreach ($sample in @('咖啡续杯？', '已第三杯', '想去看海', '那个 bug？', '差一行', '新同桌是谁呀？', '饭团也行', '记得喝水呀')) {
    Assert-True ($text.Contains($sample)) "new dialogue line missing: $sample"
  }
}

Test-Case 'v3.1 deco props: 8 centered defs, 14 user-picked floor slots, 6 theme props, decor mode + flip + dynamic stand' {
  $text = [System.IO.File]::ReadAllText($petc, [System.Text.Encoding]::UTF8)
  $defs = Get-ScriptLiteral 'PropDefs'
  $slots = Get-ScriptLiteral 'PlacementSlots'
  Assert-Eq $defs.Count 8 'PropDefs count'
  Assert-Eq $slots.Count 14 'PlacementSlots count'
  $slotSeen = @{}
  foreach ($sp in $slots) {
    $k = "$([int]$sp.x),$([int]$sp.y)"
    Assert-True (-not $slotSeen.ContainsKey($k)) "duplicate slot $k"
    $slotSeen[$k] = $true
    Assert-True ([double]$sp.x -ge 220 -and [double]$sp.x -le 1110 -and [double]$sp.y -ge 250 -and [double]$sp.y -le 700) "slot out of office floor $k"
  }
  foreach ($known in @(@(660, 271), @(607, 297), @(342, 427), @(289, 453), @(236, 479), @(1084, 479), @(289, 505), @(342, 531), @(395, 557), @(448, 583), @(501, 609), @(554, 635), @(607, 661), @(660, 687))) {
    Assert-True $slotSeen.ContainsKey("$($known[0]),$($known[1])") "missing measured floor slot $($known[0]),$($known[1])"
  }
  foreach ($bad in @(@(554, 323), @(1031, 505), @(819, 505), @(607, 401), @(872, 531), @(713, 453), @(978, 531))) {
    Assert-True (-not $slotSeen.ContainsKey("$($bad[0]),$($bad[1])")) "unselected tile must not be a placement slot: $($bad[0]),$($bad[1])"
  }
  foreach ($id in @('water_cooler', 'coffee_machine', 'christmas_tree', 'kumquat_tree', 'jack_o_lantern', 'mooncakes_table', 'rose_bouquet', 'sakura_bonsai')) {
    Assert-True ($defs.Contains($id)) "missing prop def $id"
    $def = $defs[$id]
    Assert-True (Test-Path -LiteralPath (Join-Path $petDir ([string]$def.file))) "prop file missing $id -> $($def.file)"
    Assert-True ([double]$def.width -gt 0 -and [double]$def.height -gt 0 -and [double]$def.scale -gt 0) "prop size/scale invalid $id"
    Assert-True ([Math]::Abs([double]$def.pivotX - ([double]$def.width / 2.0)) -lt 0.001) "pivotX must stay centered so mirror flip keeps the anchor: $id"
    Assert-True ([int]$def.defaultSlot -ge 0 -and [int]$def.defaultSlot -lt $slots.Count) "defaultSlot out of range $id"
  }
  Assert-Eq ([double]$defs['water_cooler'].width) 36 'water cooler width (v3.1)'
  Assert-Eq ([double]$defs['water_cooler'].height) 52 'water cooler height (v3.1)'
  Assert-Eq ([double]$defs['water_cooler'].scale) 2.9 'water cooler render scale (v3.1)'
  Assert-Eq ([int]$defs['water_cooler'].defaultSlot) 5 'water cooler default tile'
  Assert-Eq ([int]$defs['coffee_machine'].defaultSlot) 2 'coffee machine default tile (#22 left-wall floor next to the tree)'
  Assert-Eq ([int]$defs['christmas_tree'].defaultSlot) 3 'holiday props default to the left-wall tile'
  Assert-Eq ([double]$defs['coffee_machine'].interactX) -52 'coffee interact offset x (v3.1)'
  Assert-Eq ([double]$defs['coffee_machine'].interactY) 16 'coffee interact offset y'
  Assert-Eq $defs['water_cooler'].kind 'facility' 'water cooler must be a facility'
  Assert-Eq $defs['coffee_machine'].kind 'facility' 'coffee machine must be a facility'
  $map = Get-ScriptLiteral 'ThemeHolidayProp'
  Assert-Eq $map.Count 6 'holiday prop mapping count'
  Assert-Eq $map['christmas'] 'christmas_tree' 'christmas prop'
  Assert-Eq $map['lunar_new_year'] 'kumquat_tree' 'lunar new year prop'
  Assert-Eq $map['halloween'] 'jack_o_lantern' 'halloween prop'
  Assert-Eq $map['mid_autumn'] 'mooncakes_table' 'mid-autumn prop'
  Assert-Eq $map['valentine'] 'rose_bouquet' 'valentine prop'
  Assert-Eq $map['sakura_spring'] 'sakura_bonsai' 'sakura prop'
  $labels = Get-ScriptLiteral 'ThemeLabels'
  foreach ($t in @('auto', 'default', 'christmas', 'lunar_new_year', 'halloween', 'mid_autumn', 'valentine', 'sakura_spring')) {
    Assert-True ($labels.ContainsKey($t)) "theme label missing $t"
  }
  Assert-True ($text.Contains("'mid_autumn', 'valentine', 'sakura_spring'")) 'theme menu must list the three new themes'
  foreach ($needle in @('Initialize-Props', 'Update-PropVisuals', 'Get-PropAtPoint', 'Save-PropPositions', 'Reset-PropPositions', 'Sync-IdleDrinkTrips', '摆件归位', '装修模式', '完成装修', 'DebugDecorMode', 'Find-NearestFreeSlot', 'Update-SlotVisuals', 'Set-DecorMode', 'Resolve-PropCollisions', 'PropFlipX', 'for ($f = 0; $f -lt 11; $f++)')) {
    Assert-True ($text.Contains($needle)) "v3.1 integration missing: $needle"
  }
  Assert-True (-not $text.Contains('Clamp-PropPosition')) 'old free-floating clamp should be gone'
  Assert-True ($text.Contains('if (-not $script:DecorMode) { $e.Handled = $true; return }')) 'normal mode must not drag props'
  Assert-True ($text.Contains('Find-NearestFreeSlot $wantX $wantY $dragId')) 'decor drag must snap to the nearest free floor tile'
  Assert-True ($text.Contains('flip = -not [bool]$propSlot.flip')) 'clicking a prop in decor mode must toggle mirror'
  Assert-True ($text.Contains("`$propSlot = `$script:PropState[`$dragId]")) 'decor click uses the clicked prop state'
  Assert-True ($text.Contains('$visible = ([string]$def.theme -eq [string]$script:ThemeName)')) 'holiday prop visibility must compare its theme key with the active theme name'
  Assert-True ($text.Contains('$isVisible = ([string]$def.theme -eq [string]$script:ThemeName)')) 'collision resolution must use the same holiday theme visibility rule'
  $startDecision = Get-FunctionText 'Start-IdleNextDecision'
  Assert-True ($startDecision.Contains('Start-IdleDrinkTrip')) 'drink decisions must use dynamic facility routing'
  $drinkRoute = Get-FunctionText 'Get-IdleDrinkRoute'
  Assert-True ($drinkRoute.Contains('Get-StandPoint') -and $drinkRoute.Contains('Get-IdleNearestNodeKey')) 'drink route must resolve live stand point via network gateway'
  $ambient = Get-FunctionText 'Update-AmbientLife'
  Assert-True ($ambient.Contains("PropState['water_cooler']")) 'cooler bubbles must follow the placed water cooler'
  Assert-True ($text.Contains('Sync-IdleDrinkTrips $dragId (Get-PetNowMs)')) 'dropping a facility should retarget active drink trips'

  # Slot snapping: nearest measured floor tile for legacy/default anchors.
  $script:PlacementSlots = $slots
  Invoke-Expression (Get-FunctionText 'Find-NearestSlot')
  Assert-Eq (Find-NearestSlot 274.0 468.0) 3 'old holiday anchor snaps to left-wall tile'
  Assert-Eq (Find-NearestSlot 1076.0 470.0) 5 'water default snaps to right-wall tile'
  Assert-Eq (Find-NearestSlot 968.0 532.0) 5 'old coffee anchor now snaps to the nearest remaining tile (#45)'

  # Dynamic stand point = live facility position + interact_offset_native.
  $script:PropDefs = $defs
  $script:PropState = @{
    water_cooler = @{ x = 500.0; y = 400.0; slot = 5; flip = $false }
    coffee_machine = @{ x = 342.0; y = 427.0; slot = 2; flip = $false }
  }
  Invoke-Expression (Get-FunctionText 'Get-StandPoint')
  $stand = Get-StandPoint 'water_cooler'
  Assert-True ([Math]::Abs([double]$stand.x - 452.0) -lt 0.001 -and [Math]::Abs([double]$stand.y - 416.0) -lt 0.001) "dynamic water stand mismatch: $($stand.x),$($stand.y)"
  $standCoffee = Get-StandPoint 'coffee_machine'
  Assert-True ([Math]::Abs([double]$standCoffee.x - 290.0) -lt 0.001 -and [Math]::Abs([double]$standCoffee.y - 443.0) -lt 0.001) "dynamic coffee stand mismatch: $($standCoffee.x),$($standCoffee.y)"
  $ws = $slots[5]
  $script:PropState['water_cooler'] = @{ x = [double]$ws.x; y = [double]$ws.y; slot = 5; flip = $false }
  $standDefault = Get-StandPoint 'water_cooler'
  Assert-True ([Math]::Abs([double]$standDefault.x - 1036.0) -lt 0.001 -and [Math]::Abs([double]$standDefault.y - 495.0) -lt 0.001) "default water stand mismatch: $($standDefault.x),$($standDefault.y)"
  # Mirroring is visual only: the stand point does not jump sides.
  $script:PropState['water_cooler'].flip = $true
  $standFlipped = Get-StandPoint 'water_cooler'
  Assert-True ([Math]::Abs([double]$standFlipped.x - 1036.0) -lt 0.001 -and [Math]::Abs([double]$standFlipped.y - 495.0) -lt 0.001) 'mirror flip must not move the drink stand'

  # A tile already occupied by a visible prop is skipped while snapping another prop.
  $script:PropOrder = Get-ScriptLiteral 'PropOrder'
  $script:PropState['water_cooler'] = @{ x = 1084.0; y = 479.0; slot = 5; flip = $false }
  $script:PropImgs = @{
    water_cooler = @{ Visibility = 'Visible' }
    coffee_machine = @{ Visibility = 'Collapsed' }
  }
  Invoke-Expression (Get-FunctionText 'Find-NearestFreeSlot')
  $free = Find-NearestFreeSlot 974.0 532.0 'coffee_machine'
  Assert-Eq $free 13 'occupied tile 5 must be skipped; nearest free selected tile is 13'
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
function Save-MainState([string]$name, [array]$sessions) {
  $state = @{ instanceId = 'test-instance'; hostPid = 20724; inputFocused = $false; sessions = $sessions }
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
  $none5700 = Invoke-PetRender $stateNone 'none-5700.png' 5700
  $none7700 = Invoke-PetRender $stateNone 'none-7700.png' 7700
  $none9700 = Invoke-PetRender $stateNone 'none-9700.png' 9700
  $done5000 = Invoke-PetRender $stateDone 'done-5000.png' 5000
  $leave500 = Invoke-PetRender $stateActive 'leave-500.png' 5000 500
  $leave2500 = Invoke-PetRender $stateActive 'leave-2500.png' 5000 2500
  $leave4500 = Invoke-PetRender $stateActive 'leave-4500.png' 5000 4500
  $sixSessions = @()
  for ($k = 0; $k -lt 6; $k++) { $sixSessions += @{ id = "work-$k"; title = "Work $k"; state = 'running'; updatedAt = 100 - $k } }
  $sevenSessions = @($sixSessions) + @(@{ id = 'work-6'; title = 'Work 6'; state = 'running'; updatedAt = 94 })
  $seven6 = Invoke-PetRender (Save-MainState 'seven-6' $sixSessions) 'seven-6.png' 5000
  $seven7 = Invoke-PetRender (Save-MainState 'seven-7' $sevenSessions) 'seven-7.png' 5000

  Test-Case 'render: active sub-agents draw baby whales around parent' {
    $d = [WhaleImgDiff]::DiffPixels($active5000, $none5000)
    Assert-True ($d -gt 200) "active should differ from no-sub baseline by many pixels (diff=$d)"
  }

  Test-Case 'render: a stale done state is never shown as napping' {
    $d = [WhaleImgDiff]::DiffPixels($done5000, $none5000)
    Assert-Eq $d 0 'done state should render identically to no-sub baseline'
  }

  Test-Case 'render: finished sub-agents do brief done, then exit_run, then vanish' {
    $dDone = [WhaleImgDiff]::DiffPixels($leave500, $none5700)
    Assert-True ($dDone -gt 30) "at t=500ms (brief done phase) they should be visible (diff=$dDone)"
    $dExit = [WhaleImgDiff]::DiffPixels($leave2500, $none7700)
    Assert-True ($dExit -gt 30) "at t=2500ms (exit_run, 180 px/s) they should be visible (diff=$dExit)"
    $dGone = [WhaleImgDiff]::DiffPixels($leave4500, $none9700)
    Assert-Eq $dGone 0 'after done + exit_run all finished sub-whales must be gone'
  }

  Test-Case 'render: after all sub-agents complete the parent scene equals no-sub baseline' {
    # leave-4500 is the same state/time as none-9700 once done + exit + door close completes.
    $d = [WhaleImgDiff]::DiffPixels($leave4500, $none9700)
    Assert-Eq $d 0 'final scene should match the no-sub baseline'
  }

  Test-Case 'render: seventh active working session shows +N queue badge beside the door' {
    $d = [WhaleImgDiff]::DiffPixels($seven7, $seven6)
    Assert-True ($d -gt 200) "seventh session should add the +1 queue badge (diff=$d)"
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
