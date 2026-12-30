#requires -Version 7
# Lists the commits of upstream OpenDeezer (github.com/Cycl0o0/OpenDeezer) since the last one
# looked at that touch the engine: internal/deezer, internal/audio, internal/engine, corelib or
# mobile, then the calls corelib and mobile gained or lost (what a front end can now use).
# Unauthenticated requests to GitHub's public API; nothing is
# sent but the repository's name and the paths. Run by hand; it runs on no schedule.
#
# Usage: scripts/upstream-watch.ps1 [-Seen]
#   -Seen  records upstream's newest commit as looked at (docs/research/upstream.txt).
param([switch]$Seen)
$ErrorActionPreference = 'Stop'
$repo = 'Cycl0o0/OpenDeezer'
$paths = 'internal/deezer', 'internal/audio', 'internal/engine', 'corelib', 'mobile'
$file = Join-Path $PSScriptRoot '..\docs\research\upstream.txt'
$last = (Get-Content $file -TotalCount 1).Trim()
$headers = @{ 'User-Agent' = 'upstream-watch'; Accept = 'application/vnd.github+json' }

# Seven requests whatever the gap (GitHub allows 60 an hour without a token): the date of the
# last commit looked at, then each path's commits since it.
$since = (Invoke-RestMethod -Headers $headers "https://api.github.com/repos/$repo/commits/$last").commit.committer.date
$found = @{}
foreach ($p in $paths) {
    $page = Invoke-RestMethod -Headers $headers ("https://api.github.com/repos/$repo/commits?path={0}&since={1}&per_page=100" -f $p, $since.ToString('o'))
    foreach ($c in $page) {
        if ($c.sha -eq $last) { continue }
        if (-not $found[$c.sha]) { $found[$c.sha] = [pscustomobject]@{ Commit = $c; Paths = [System.Collections.Generic.List[string]]::new() } }
        $found[$c.sha].Paths.Add($p)
    }
}
$list = $found.Values | Sort-Object { $_.Commit.commit.committer.date }
foreach ($e in $list) {
    '{0}  {1}  {2}  [{3}]' -f $e.Commit.sha.Substring(0, 7), $e.Commit.commit.committer.date.ToString('yyyy-MM-dd'), ($e.Commit.commit.message -split "`n")[0], ($e.Paths -join ', ')
}
# The exported calls: a changed signature shows as one line lost and one gained. GitHub's
# comparison names at most 300 files, and gives a large file no patch; both are said.
$files = (Invoke-RestMethod -Headers $headers "https://api.github.com/repos/$repo/compare/$last...HEAD").files
if (@($files).Count -ge 300) { 'The comparison is cut at 300 files: calls may be missing below.' }
foreach ($f in $files | Where-Object { $_.filename -match '^(corelib|mobile)/.*\.go$' -and $_.filename -notmatch '_test\.go$' }) {
    if (-not $f.patch) { "$($f.filename): no patch given, read it by hand"; continue }
    $f.patch -split "`n" | Where-Object { $_ -match '^[+-]func [A-Z]' } | ForEach-Object { '{0}: {1}' -f $f.filename, ($_ -replace '\s*\{.*$', '') }
}
"$(@($list).Count) upstream commits since $($last.Substring(0, 7)) touch the engine."
if ($Seen) {
    $newest = (Invoke-RestMethod -Headers $headers "https://api.github.com/repos/$repo/commits?per_page=1")[0].sha
    $lines = Get-Content $file
    $lines[0] = $newest
    Set-Content -Path $file -Value $lines
    "Recorded $($newest.Substring(0, 7)) as looked at."
}
