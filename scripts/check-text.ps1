# Text checks for check.ps1's vet lane. Prints one line per problem and "text exit N" (0 when
# none), as the vet lane's other steps do.
param([string]$Root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path)

$problems = [System.Collections.Generic.List[string]]::new()
function Add-Problem([string]$line) { $problems.Add($line) }
function Get-Text([string]$path) { [IO.File]::ReadAllText($path) }
function Get-Sources([string]$dir, [string[]]$include) {
    Get-ChildItem (Join-Path $Root $dir) -Recurse -File -Include $include |
        Where-Object { $_.FullName -notmatch '[\\/](bin|obj|build|\.gradle|\.cxx|generated)[\\/]' }
}
function Get-Matches([string[]]$texts, [string]$pattern) {
    $set = [System.Collections.Generic.HashSet[string]]::new()
    foreach ($t in $texts) {
        foreach ($m in [regex]::Matches($t, $pattern)) {
            $g = @($m.Groups | Select-Object -Skip 1 | Where-Object Success)
            if ($g.Count) { [void]$set.Add($g[0].Value) }
        }
    }
    , $set
}
# Compares the keys a host's code uses with its catalog (base) and with each translation: a
# key used and missing, a key kept and unused, a translation missing a key or keeping an extra.
# A plural form (Days_Few) is one only some languages have, so a translation keeps its own.
function Test-Catalog([string]$host_, $used, $base, [hashtable]$translations, [scriptblock]$dynamic = { $false }) {
    $plural = '_(Zero|One|Two|Few|Many|Other)$'
    foreach ($k in $used) { if (-not $base.Contains($k)) { Add-Problem "${host_}: used, not in the catalog: $k" } }
    foreach ($k in $base) { if (-not $used.Contains($k) -and -not (& $dynamic $k)) { Add-Problem "${host_}: in the catalog, unused: $k" } }
    foreach ($lang in $translations.Keys) {
        $tr = $translations[$lang]
        foreach ($k in $base) { if (-not $tr.Contains($k) -and $k -notmatch $plural) { Add-Problem "${host_} ${lang}: missing $k" } }
        foreach ($k in $tr) { if (-not $base.Contains($k) -and $k -notmatch $plural) { Add-Problem "${host_} ${lang}: not in the base catalog: $k" } }
    }
}

# CHANGELOG.md: a bullet appears once in the whole file.
$changelog = Get-Content (Join-Path $Root 'CHANGELOG.md')
$changelog | Where-Object { $_ -like '- *' } | Group-Object | Where-Object Count -gt 1 | ForEach-Object {
    Add-Problem "CHANGELOG.md: bullet repeated $($_.Count) times: $($_.Name.Substring(0, [Math]::Min(80, $_.Name.Length)))"
}

# Comments name no version or batch: those belong in CHANGELOG.md and git.
$tag = '(//|/\*|^\s*\*|^\s*#|<!--).*(\bv\d+\.\d+\b|\bbatch \d+\b|\bB\d{1,2}\b)'
Get-Sources 'gui' '*.cs', '*.swift', '*.kt', '*.c', '*.cpp', '*.h', '*.strings' + (Get-Sources 'internal' '*.go') + (Get-Sources 'corelib' '*.go') + (Get-Sources 'mobile' '*.go') |
    Select-String -Pattern $tag | ForEach-Object {
        Add-Problem "comment with a version or batch tag: $($_.Path.Substring($Root.Length + 1)):$($_.LineNumber)"
    }

# Android: R.string and @string keys against values/strings.xml and its translations.
$res = Join-Path $Root 'gui/android/app/src/main/res'
$keyOf = 'name="([A-Za-z0-9_]+)"'
$androidCode = (Get-Sources 'gui/android/app/src' '*.kt', '*.xml' | Where-Object { $_.FullName -notmatch '[\\/]values' } | ForEach-Object { Get-Text $_.FullName })
$androidUsed = Get-Matches $androidCode '(?<![.\w])R\.(?:string|plurals)\.([A-Za-z0-9_]+)|@(?:string|plurals)/([A-Za-z0-9_]+)'
$androidUsed2 = Get-Matches $androidCode '@(?:string|plurals)/([A-Za-z0-9_]+)'
$androidUsed.UnionWith($androidUsed2); [void]$androidUsed.Remove('')
$androidBaseText = Get-Text (Join-Path $res 'values/strings.xml')
$androidBase = Get-Matches @([regex]::Replace($androidBaseText, '<string [^>]*translatable="false"[^>]*>.*?</string>', '', 'Singleline')) "<(?:string|plurals) $keyOf"
$androidFixed = Get-Matches @($androidBaseText) "<string $keyOf[^>]*translatable=`"false`""
$androidAll = [System.Collections.Generic.HashSet[string]]::new($androidBase); $androidAll.UnionWith($androidFixed)
$androidTr = @{}
Get-ChildItem $res -Directory -Filter 'values-*' | Where-Object { Test-Path (Join-Path $_.FullName 'strings.xml') } | ForEach-Object {
    $androidTr[$_.Name] = Get-Matches @(Get-Text (Join-Path $_.FullName 'strings.xml')) "<(?:string|plurals) $keyOf"
}
foreach ($k in $androidUsed) { if (-not $androidAll.Contains($k)) { Add-Problem "Android: used, not in the catalog: $k" } }
foreach ($k in $androidAll) { if (-not $androidUsed.Contains($k)) { Add-Problem "Android: in the catalog, unused: $k" } }
Test-Catalog 'Android' $androidBase $androidBase $androidTr

# Windows: resw keys against the string literals of the C# code (a key may be passed along before
# Loc reads it), and the prefixes the code completes ("Link_Copied_" + kind).
$win = Join-Path $Root 'gui/windows/Strings'
$csText = Get-Sources 'gui/windows' '*.cs', '*.xaml' | ForEach-Object { Get-Text $_.FullName }
$winLiterals = Get-Matches $csText '"([A-Za-z][A-Za-z0-9]*_[A-Za-z0-9_]*)"'
# Prefixes the code completes ("Link_Copied_" + kind), and plural keys (Loc.Plural("Days", n): Days_One, ...).
$winPrefixes = [string[]]@((Get-Matches $csText '"([A-Za-z][A-Za-z0-9]*_[A-Za-z0-9_]*_?)"\s*\+') | ForEach-Object { $_ })
$winPlurals = Get-Matches $csText 'Loc\.Plural\(\s*"([^"]+)"'
$winPrefixes += [string[]]@($winPlurals | ForEach-Object { "${_}_" })
$winBase = Get-Matches @(Get-Text (Join-Path $win 'en-US/Resources.resw')) '<data name="([^"]+)"'
$winUsed = [System.Collections.Generic.HashSet[string]]::new()
foreach ($k in $winBase) { if ($winLiterals.Contains($k)) { [void]$winUsed.Add($k) } }
$winLoc = Get-Matches $csText 'Loc\.(?!Plural)\w+\(\s*"([^"]+)"\s*[,)]'
foreach ($k in $winLoc) { if (-not $winBase.Contains($k)) { Add-Problem "Windows: used, not in the catalog: $k" } }
$winTr = @{}
Get-ChildItem $win -Directory | Where-Object Name -ne 'en-US' | ForEach-Object {
    $winTr[$_.Name] = Get-Matches @(Get-Text (Join-Path $_.FullName 'Resources.resw')) '<data name="([^"]+)"'
}
$winDynamic = { param($k) $k -match '\.(Text|Content|Header|PlaceholderText|ToolTipService\.ToolTip|AutomationProperties\.Name)$' -or @($winPrefixes | Where-Object { $k.StartsWith($_) }).Count -gt 0 }
Test-Catalog 'Windows' $winUsed $winBase $winTr $winDynamic

# C and C++ adjacent literals ("a" "b") are one string.
function Join-Literals([string]$t) { [regex]::Replace($t, '(?<!\\)"[ \t]*\r?\n[ \t]*"', '') }

# GNOME: _(), N_() and ngettext() strings against the .pot and each .po; a msgid only the
# desktop file or the metainfo uses (#: data/...) is no code's.
$gnomeCode = Get-Sources 'gui/gnome/src' '*.c', '*.h' | ForEach-Object { Join-Literals (Get-Text $_.FullName) }
$cStr = '"((?:[^"\\]|\\.)*)"'
$gnomeUsed = Get-Matches $gnomeCode ('\b(?:_|N_|ngettext)\(\s*' + $cStr)
$gnomeUsed.UnionWith((Get-Matches $gnomeCode ('\bngettext\(\s*' + $cStr + '\s*,\s*"((?:[^"\\]|\\.)*)"')))
$gnomePlural = Get-Matches $gnomeCode ('\bngettext\(\s*"(?:[^"\\]|\\.)*"\s*,\s*' + $cStr)
$po = Join-Path $Root 'gui/gnome/po'
$msgid = '(?m)^msgid ' + $cStr
$potText = (Get-Text (Join-Path $po 'purpledisc-gnome.pot')) -replace '"\r?\n"', ''
$gnomeBase = Get-Matches @($potText) $msgid
[void]$gnomeBase.Remove('')
$gnomeData = Get-Matches @([regex]::Matches($potText, '(?m)^#: data/[^\r\n]*\r?\n(?:#[^\r\n]*\r?\n)*msgid "((?:[^"\\]|\\.)*)"') | ForEach-Object { $_.Value }) $msgid
$gnomeAll = [System.Collections.Generic.HashSet[string]]::new($gnomeUsed); $gnomeAll.UnionWith($gnomePlural)
$gnomeTr = @{}
Get-ChildItem $po -Filter '*.po' | ForEach-Object {
    $s = Get-Matches @((Get-Text $_.FullName) -replace '"\r?\n"', '') $msgid; [void]$s.Remove(''); $gnomeTr[$_.BaseName] = $s
}
Test-Catalog 'GNOME' $gnomeUsed $gnomeBase $gnomeTr { param($k) $gnomePlural.Contains($k) -or $gnomeData.Contains($k) }

# KDE: tr(), translate() and the NOOP macros' strings against each .ts (Qt Linguist keeps no base catalog: the
# sources are the English).
$kdeCode = Get-Sources 'gui/kde/src' '*.cpp', '*.h' | ForEach-Object { Join-Literals (Get-Text $_.FullName) }
$kdeUsed = Get-Matches $kdeCode ('\b(?:tr\(|QT_TR_NOOP\(|(?:translate|QT_TRANSLATE_NOOP)\(\s*"[^"]*"\s*,)\s*' + $cStr)
Get-ChildItem (Join-Path $Root 'gui/kde/i18n') -Filter '*.ts' | ForEach-Object {
    $xml = Get-Text $_.FullName
    $src = Get-Matches @([regex]::Replace($xml, '<message>\s*(?:<location[^>]*/>\s*)*<source>[^<]*</source>\s*(?:<[^>]+>\s*)*<translation type="(?:obsolete|vanished)"', '')) '<source>([^<]*)</source>'
    $dec = [System.Collections.Generic.HashSet[string]]::new()
    foreach ($s in $src) { [void]$dec.Add([System.Net.WebUtility]::HtmlDecode($s).Replace("`n", '\n').Replace('"', '\"')) }
    foreach ($k in $kdeUsed) { if (-not $dec.Contains($k)) { Add-Problem "KDE $($_.BaseName): used, not in the catalog: $k" } }
    foreach ($k in $dec) { if (-not $kdeUsed.Contains($k)) { Add-Problem "KDE $($_.BaseName): in the catalog, unused: $k" } }
}

# macOS: L() and String(localized:) keys, and the literal keys SwiftUI looks up (Text, Label,
# Button, Toggle, Section, help), against en.lproj and each translation.
$macRes = Join-Path $Root 'gui/macos/Sources/PurpleDisc/Resources'
$swStr = '"((?:[^"\\]|\\.)*)"'
$macCode = Get-Sources 'gui/macos/Sources' '*.swift' | ForEach-Object { Get-Text $_.FullName }
$macUsed = Get-Matches $macCode ('\bL\(\s*' + $swStr)
$macUsed.UnionWith((Get-Matches $macCode ('String\(localized:\s*' + $swStr)))
$macLiteral = Get-Matches $macCode ('\b(?:Text|Label|Button|Toggle|Section|help|LocalizedStringKey)\(\s*' + $swStr)
$keyLine = '(?m)^' + $swStr + '\s*='
$macBase = Get-Matches @(Get-Text (Join-Path $macRes 'en.lproj/Localizable.strings')) $keyLine
$macTr = @{}
Get-ChildItem $macRes -Directory -Filter '*.lproj' | Where-Object Name -ne 'en.lproj' | ForEach-Object {
    $macTr[$_.BaseName] = Get-Matches @(Get-Text (Join-Path $_.FullName 'Localizable.strings')) $keyLine
}
Test-Catalog 'macOS' $macUsed $macBase $macTr { param($k) $macLiteral.Contains($k) -or $k -match '\\\(|%' }

# The engine's catalog (the terminal app, Win32, the engine's own lines): i18n.T, Tf, Tn and
# TIn keys, and any Go string literal equal to a key (labels kept in tables), against
# internal/i18n/locales (the catalogs' completeness is internal/i18n's own test).
$goCode = @(Get-Sources 'internal' '*.go') + @(Get-Sources 'gui/win32' '*.go') + @(Get-Sources 'cmd' '*.go') |
    Where-Object { $_.Name -notlike '*_test.go' } | ForEach-Object { Get-Text $_.FullName }
$goStr = '"((?:[^"\\]|\\.)*)"'
$goCalled = Get-Matches $goCode ('\bi18n\.(?:T|Tf|Tn)\(\s*' + $goStr)
$goCalled.UnionWith((Get-Matches $goCode ('\bi18n\.TIn\(\s*\w+\s*,\s*' + $goStr)))
$goLiterals = Get-Matches $goCode $goStr
$goKeys = Get-Matches @(Get-Text (Join-Path $Root 'internal/i18n/locales/en.json')) ('(?m)^\s*' + $goStr + '\s*:')
# Tn("x", "xs", n) reads "x|one", "x|other", ...
foreach ($k in $goCalled) { if (-not $goKeys.Contains($k) -and -not $goKeys.Contains("$k|other")) { Add-Problem "engine catalog: used, not in en.json: $k" } }
foreach ($k in $goKeys) { if (-not $goLiterals.Contains(($k -replace '\|(zero|one|two|few|many|other)$', ''))) { Add-Problem "engine catalog: in en.json, unused: $k" } }

$problems
"text exit $([int]($problems.Count -gt 0))"
