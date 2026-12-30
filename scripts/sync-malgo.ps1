# Moves third_party/malgo to the newest malgo release and applies third_party/malgo.patch
# again (third_party/README.md). Run it whenever malgo has a new release; a patch that no
# longer applies stops here and is redone by hand against the new files.
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$git = (Get-Command git -ErrorAction SilentlyContinue).Source
if (-not $git) { $git = Get-ChildItem "$env:ProgramFiles\Microsoft Visual Studio" -Recurse -Filter git.exe -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty FullName }
if (-not $git) { throw 'git not found' }

Push-Location $root
try {
    $version = (go list -m -json github.com/gen2brain/malgo@latest | ConvertFrom-Json).Version
    $src = (go mod download -json "github.com/gen2brain/malgo@$version" | ConvertFrom-Json).Dir
    $dst = Join-Path $root 'third_party\malgo'
    Get-ChildItem $dst -File | Remove-Item -Force
    Get-ChildItem $src -File | Copy-Item -Destination $dst
    Get-ChildItem $dst -File | ForEach-Object { $_.IsReadOnly = $false }
    # The release's files have LF endings; a checkout may have given the patch CRLF.
    $patch = Join-Path ([IO.Path]::GetTempPath()) 'malgo.patch'
    [IO.File]::WriteAllText($patch, ([IO.File]::ReadAllText((Join-Path $root 'third_party\malgo.patch')) -replace "`r`n", "`n"))
    & $git -c core.autocrlf=false apply --directory=third_party/malgo $patch
    Remove-Item $patch
    if ($LASTEXITCODE) { throw "malgo.patch does not apply to ${version}: redo it by hand (third_party/README.md)" }
    go mod edit "-require=github.com/gen2brain/malgo@$version"
    foreach ($f in 'go.mod', 'third_party\README.md') {
        $t = [IO.File]::ReadAllText((Join-Path $root $f))
        [IO.File]::WriteAllText((Join-Path $root $f), ($t -replace 'malgo v\d+\.\d+\.\d+', "malgo $version"))
    }
    "third_party/malgo is malgo $version with the patch"
} finally { Pop-Location }
