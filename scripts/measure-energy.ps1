# Wakeups per second of the Android app, per thread, in the background: playing and paused
# (docs/ENERGY.md). A thread's wakeups are its context switches (voluntary and not) from
# /proc/<pid>/task over the window. Plays through the voice intent, so the account's player
# switches to the device; the run leaves it paused.
param(
    [string]$Serial = 'emulator-5560',
    [string]$Package = 'dev.scharkenberg.purpledisc.tv',
    [string]$Activity = 'dev.scharkenberg.purpledisc.tv.TvActivity',
    [string]$Query = 'daft punk',
    [int]$Seconds = 30
)
$ErrorActionPreference = 'Stop'
$adb = (Get-Command adb -ErrorAction SilentlyContinue).Source
if (-not $adb) { $adb = Join-Path $env:ANDROID_HOME 'platform-tools\adb.exe' }

function Read-Threads([string]$appPid) {
    $m = @{}
    $script = "cd /proc/$appPid/task; for t in *; do echo `$t `$(cat `$t/comm) `$(grep ctxt `$t/status); done"
    foreach ($l in (& $adb -s $Serial shell $script)) {
        if ($l -match '^(\d+) (.*) voluntary_ctxt_switches:\s*(\d+)\s*nonvoluntary_ctxt_switches:\s*(\d+)') {
            $m[$Matches[1]] = [pscustomobject]@{ Name = $Matches[2]; Switches = [int64]$Matches[3] + [int64]$Matches[4] }
        }
    }
    return , $m
}

function Measure-State([string]$label) {
    $appPid = (& $adb -s $Serial shell pidof $Package).Trim()
    $a = Read-Threads $appPid
    Start-Sleep $Seconds
    $b = Read-Threads $appPid
    $rows = $b.GetEnumerator() | ForEach-Object {
        $before = if ($a.ContainsKey($_.Key)) { $a[$_.Key].Switches } else { 0 }
        [pscustomobject]@{ Thread = "$($_.Value.Name) ($($_.Key))"; PerSecond = [math]::Round(($_.Value.Switches - $before) / $Seconds, 1) }
    } | Where-Object PerSecond -gt 0 | Sort-Object PerSecond -Descending
    "[$label] wakeups/s: $([math]::Round(($rows | Measure-Object PerSecond -Sum).Sum, 1))"
    $rows | Select-Object -First 8 | Format-Table -AutoSize | Out-String
}

& $adb -s $Serial shell am force-stop $Package
& $adb -s $Serial shell am start -n "$Package/$Activity" | Out-Null
Start-Sleep 30
& $adb -s $Serial shell input keyevent KEYCODE_HOME
Start-Sleep 10
Measure-State 'signed in, nothing played, background'
& $adb -s $Serial shell "am start -a android.media.action.MEDIA_PLAY_FROM_SEARCH --es query '$Query' -n $Package/$Activity" | Out-Null
Start-Sleep 25
& $adb -s $Serial shell input keyevent KEYCODE_HOME
# The start of a track (the download, the cache file, the decoder and the ring filling) and the
# app's own start cost more for half a minute: the window is steady playback.
Start-Sleep 40
Measure-State 'playing, background'
& $adb -s $Serial shell input keyevent KEYCODE_MEDIA_PAUSE
Start-Sleep 8
Measure-State 'paused, background'
