# Builds and runs the harness; prints its results. The window stays off screen and takes no focus.
#   .\run.ps1                    all tests but barcost (three minutes of CPU sampling); avatar loads
#                                a picture only with -Picture
#   .\run.ps1 -Only bar,states   some tests: bar, states, tiles, rows, fills, stale, transport, chrome, bell, frame, resize,
#                                backdrop, layout, cards, pane, rail, pages, offline, cost, memory, fixes, wash, avatar,
#                                hearts, fonts, back, tray, recap, textfit, barcost, slides
#   .\run.ps1 -Only textfit -Lang he-IL,sq-AL   textfit in these languages
#   .\run.ps1 -Picture <url>     also loads that profile picture (network)
param([string[]]$Only = @(), [string]$Picture = '', [string[]]$Lang = @())

$here = $PSScriptRoot
$out = Join-Path $here 'out'
dotnet build (Join-Path $here 'Harness.csproj') -c Debug -p:Platform=x64 --nologo -v q 2>&1 |
    Select-String -Pattern ' error |Build succeeded' | Select-Object -Unique | ForEach-Object { $_.Line }
# A failed build must not run the last good one: its results would describe other code.
if ($LASTEXITCODE -ne 0) { Write-Error 'harness build failed'; return }
# The build this run made (Debug x64), not an older Release copy under bin.
$exe = Get-ChildItem (Join-Path $here 'bin\x64\Debug') -Recurse -Filter PdHarness.exe -ErrorAction SilentlyContinue |
    Sort-Object LastWriteTime -Descending | Select-Object -First 1
if (-not $exe) { Write-Error 'build failed'; return }

# A throwaway profile, so the real settings, login and cache are never read.
New-Item -ItemType Directory -Force (Join-Path $out 'profile\purpledisc') | Out-Null
$result = Join-Path $out 'result.txt'
Remove-Item $result -ErrorAction SilentlyContinue
$saved = $env:APPDATA, $env:LOCALAPPDATA, $env:PATH
try {
    $env:APPDATA = $env:LOCALAPPDATA = Join-Path $out 'profile'
    # No engine, by design: an installed copy's folder on PATH would lend it its libdeezercore.dll.
    $env:PATH = ($env:PATH -split ';' | Where-Object { $_ -and -not (Test-Path (Join-Path $_ 'libdeezercore.dll')) }) -join ';'
    $env:HARNESS_OUT = $result
    $env:HARNESS_LANG = $Lang -join ','
    $env:HARNESS_ONLY = $Only -join ','
    $env:HARNESS_PICTURE = $Picture
    # Its own working directory: Windows would otherwise find libdeezercore.dll in the caller's.
    $p = Start-Process $exe.FullName -PassThru -WorkingDirectory $out
    # 25 minutes: the full run takes about 16 (text fit alone about 8) since batch 64's pages.
    if (-not $p.WaitForExit(1500000)) { $p.Kill(); 'timed out' }
}
finally {
    $env:APPDATA, $env:LOCALAPPDATA, $env:PATH = $saved
    Remove-Item Env:HARNESS_OUT, Env:HARNESS_ONLY, Env:HARNESS_PICTURE -ErrorAction SilentlyContinue
}
$lines = Get-Content $result -ErrorAction SilentlyContinue
$lines
# A run that died before its end, or exited with an error, is a failure for the check.
if ($lines -notcontains '=== done') { 'FATAL: the harness ended before "=== done"' }
if ($p -and $p.HasExited -and $p.ExitCode -ne 0) { "FATAL: the harness exited with code $($p.ExitCode)" }
