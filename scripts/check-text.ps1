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

# Comments name no version or batch: those belong in CHANGELOG.md and git. (A URL's "//" is no
# comment.) The list is built in expression mode, so every folder is scanned, not only gui.
$tag = '((?<!:)//|/\*|^\s*\*|^\s*#|<!--).*(\bv\d+\.\d+\b|\bbatch \d+\b|\bB\d{1,2}\b)'
@(Get-Sources 'gui' @('*.cs', '*.swift', '*.kt', '*.c', '*.cpp', '*.h', '*.strings', '*.xml', '*.resw')) + @(Get-Sources 'internal' '*.go') +
    @(Get-Sources 'corelib' '*.go') + @(Get-Sources 'mobile' '*.go') |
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
# The translations against the base (used and unused keys are the two lines above, which also
# know the translatable="false" ones): the base as "used" only so they are not reported twice.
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
$macUsed = Get-Matches $macCode ('\bLf?\(\s*' + $swStr)
$macUsed.UnionWith((Get-Matches $macCode ('String\(localized:\s*' + $swStr)))
$macLiteral = Get-Matches $macCode ('\b(?:Text|Label|Button|Toggle|Section|help|LocalizedStringKey)\(\s*' + $swStr)
$keyLine = '(?m)^' + $swStr + '\s*='
$macBase = Get-Matches @(Get-Text (Join-Path $macRes 'en.lproj/Localizable.strings')) $keyLine
$macTr = @{}
Get-ChildItem $macRes -Directory -Filter '*.lproj' | Where-Object Name -ne 'en.lproj' | ForEach-Object {
    $macTr[$_.BaseName] = Get-Matches @(Get-Text (Join-Path $_.FullName 'Localizable.strings')) $keyLine
}
# A literal with \(...) (Text("Signed in as \(name)")) looks up its key with each interpolation
# as a format specifier (%@, %lld, %d, %f ...): those keys are used too.
$macFormats = @(@(Get-Matches $macCode ('\b(?:Text|Label|Button|Toggle|Section|help|LocalizedStringKey|L|String\(localized:)\(?\s*' + $swStr)) +
    @(Get-Matches $macCode ('String\(localized:\s*' + $swStr)) | Where-Object { $_ -match '\\\(' } | ForEach-Object {
        '^' + (([regex]::Split($_, '\\\((?:[^()]|\([^()]*\))*\)') | ForEach-Object { [regex]::Escape($_) }) -join '%(?:\d+\$)?(?:@|lld|ld|d|f|lf|\.\d+f)') + '$'
    })
$macInterp = { param($k) foreach ($r in $macFormats) { if ($k -match $r) { return $true } }; $false }
Test-Catalog 'macOS' $macUsed $macBase $macTr { param($k) $macLiteral.Contains($k) -or $k -match '\\\(' -or (& $macInterp $k) }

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

# Notes for the owner, not problems: in one language, two keys of one group (a menu, the pane, a
# page: the key's prefix, Nav_, Menu_, Settings_ ...) whose English differs but whose translations
# are the same or near it (Albanian "Këngët e preferuara" beside "Të preferuarat"); and a
# translation more than twice its English length. Windows' and Android's catalogs, and the engine's.
function Get-Words([string]$s) {
    , @([regex]::Matches($s.ToLowerInvariant(), '\p{L}{5,}') | ForEach-Object { $_.Value } | Sort-Object -Unique)
}
# Two labels (three words at most) read the same or nearly: equal, or one's words all in the other.
function Test-Near([string]$a, [string]$b) {
    if ($a -eq $b) { return $true }
    $wa = Get-Words $a; $wb = Get-Words $b
    if ($wa.Count -eq 0 -or $wb.Count -eq 0 -or $wa.Count -gt 3 -or $wb.Count -gt 3) { return $false }
    $small, $big = if ($wa.Count -le $wb.Count) { $wa, $wb } else { $wb, $wa }
    return @($small | Where-Object { $big -notcontains $_ }).Count -eq 0
}
$notes = [System.Collections.Generic.List[string]]::new()
function Read-Pairs([string]$path, [string]$pattern) {
    $map = [ordered]@{}
    foreach ($m in [regex]::Matches((Get-Text $path), $pattern, 'Singleline')) { $map[$m.Groups[1].Value] = [Net.WebUtility]::HtmlDecode($m.Groups[2].Value) }
    $map
}
$catalogs = @()
$reswPattern = '<data name="([^"]+)"[^>]*>\s*<value>(.*?)</value>'
$enResw = Read-Pairs (Join-Path $win 'en-US/Resources.resw') $reswPattern
Get-ChildItem $win -Directory | Where-Object Name -ne 'en-US' | ForEach-Object {
    $catalogs += , @("Windows $($_.Name)", $enResw, (Read-Pairs (Join-Path $_.FullName 'Resources.resw') $reswPattern), '_')
}
$xmlPattern = '<string name="([^"]+)"[^>]*>(.*?)</string>'
$enXml = Read-Pairs (Join-Path $res 'values/strings.xml') $xmlPattern
Get-ChildItem $res -Directory -Filter 'values-*' | Where-Object { Test-Path (Join-Path $_.FullName 'strings.xml') } | ForEach-Object {
    $catalogs += , @("Android $($_.Name)", $enXml, (Read-Pairs (Join-Path $_.FullName 'strings.xml') $xmlPattern), '_')
}
Get-ChildItem (Join-Path $Root 'internal/i18n/locales') -Filter '*.json' | Where-Object Name -ne 'en.json' | ForEach-Object {
    # Keys differ only in case ("Artist", "artist"), so a case-sensitive table.
    $tr = Get-Content $_.FullName -Raw | ConvertFrom-Json -AsHashtable
    $en = [Collections.Specialized.OrderedDictionary]::new([StringComparer]::Ordinal); foreach ($k in $tr.Keys) { $en[$k] = ($k -replace '\|(zero|one|two|few|many|other)$', '') }
    $catalogs += , @("engine $($_.BaseName)", $en, $tr, '')
}
foreach ($c in $catalogs) {
    $name, $en, $tr, $sep = $c
    foreach ($k in $tr.Keys) {
        if ($en.Contains($k) -and $en[$k].Length -ge 8 -and $tr[$k].Length -gt 2 * $en[$k].Length) {
            $notes.Add("note $name long: $k ($($en[$k].Length) to $($tr[$k].Length)): $($tr[$k])")
        }
    }
    if ($sep -eq '') { continue }
    $groups = $tr.Keys | Where-Object { $en.Contains($_) -and $_.Contains($sep) } | Group-Object { $_.Substring(0, $_.IndexOf($sep)) }
    foreach ($g in $groups) {
        $keys = @($g.Group)
        for ($i = 0; $i -lt $keys.Count; $i++) {
            for ($j = $i + 1; $j -lt $keys.Count; $j++) {
                $a = $keys[$i]; $b = $keys[$j]
                $plural = '_(Zero|One|Two|Few|Many|Other)$'
                if (($a -replace $plural, '') -eq ($b -replace $plural, '') -or ($tr[$a] -split '\s+').Count -gt 4 -or ($tr[$b] -split '\s+').Count -gt 4) { continue }
                # English that shares a word is related on purpose (Queue, Remove from queue).
                $ea = @([regex]::Matches($en[$a].ToLowerInvariant(), '\p{L}{4,}') | ForEach-Object { $_.Value.Substring(0, 4) })
                $eb = @([regex]::Matches($en[$b].ToLowerInvariant(), '\p{L}{4,}') | ForEach-Object { $_.Value.Substring(0, 4) })
                if (@($ea | Where-Object { $eb -contains $_ }).Count -gt 0) { continue }
                if (Test-Near $tr[$a] $tr[$b]) {
                    $notes.Add("note $name near: $a '$($tr[$a])' and $b '$($tr[$b])' (English '$($en[$a])', '$($en[$b])')")
                }
            }
        }
    }
}


# ---- Catalog lint: every app's translations against their English ----
# Per key: the same placeholders (a multiset: %1$s, {0}, %d ...); the plural forms each language
# needs (CLDR: a missing one is a problem, an extra one a note); no empty value; no value left in
# English unless it is a name or a word the language shares (the allowlist below); no GNOME fuzzy
# or KDE unfinished entry; no British spelling in the English; the old name and assistant names
# nowhere in a catalog.
$cldr = @{
    en = 'one other'; ar = 'zero one two few many other'; de = 'one other'; es = 'one other'; fr = 'one other'
    he = 'one other'; hi = 'one other'; ru = 'one few many other'; sq = 'one other'; zh = 'other'
}
# Forms a language may have beyond those (CLDR's "many" for a million in Spanish and French, the
# Hebrew dual): not every platform selects them, so neither required nor noted.
$cldrMay = @{ es = 'many'; fr = 'many'; he = 'two many' }
# The language of a catalog's folder or file name (values-zh-rCN, zh-Hans.lproj, zh_CN.po, iw).
function Get-Lang([string]$name) {
    $l = ($name -replace '^values-|\.lproj$|\.po$|^purpledisc_|\.ts$|\.json$', '').ToLowerInvariant()
    $l = ($l -split '[-_]')[0]
    if ($l -eq 'iw') { 'he' } else { $l }
}
# Names and words a translation keeps as they are in English.
$sameOk = [System.Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
@('Deezer', 'Flow', 'Purple Disc', 'PurpleDisc', 'ReplayGain', 'HiFi (FLAC)', 'kbps', 'Connect', 'Scrobbling', 'ListenBrainz', 'Last.fm',
  'LRCLIB', 'My Deezer Year', 'My Deezer Month', 'Music Together', 'Token', 'Terminal', 'Album', 'Albums', 'Artist', 'Podcasts', 'Playlist',
  'Playlists', 'Rock', 'Pop', 'Jazz', 'Chill', 'Motivation', 'Party', 'Charts', 'Code', 'Genres', 'Stations', 'Volume', 'Status', 'App',
  'Equalizer', 'Crossfade', 'Offline', 'LIVE', 'Normal (MP3 128)', 'High (MP3 320)', 'April', 'August', 'September', 'November', 'Description',
  'Actions', 'Pause', 'Notifications', 'Concerts', 'Top genres', 'Discord', 'GitHub', 'ARL', 'BPM', 'ISRC', 'FLAC', 'MP3', 'AAC', 'Opus',
  'QR', 'Windows', 'Linux', 'macOS', 'iOS', 'Android', 'Android TV', 'GNOME', 'KDE', 'Win32', 'OK', 'Info', 'Stop', 'Radio', 'Mix', 'Fan', 'Fans',
  'Cache', 'Streaming', 'Stream', 'Album A–Z', 'Normal', 'Premium', 'Free', 'Pro', 'Total', 'Pin', 'Live', 'Shuffle', 'Repeat', 'Chat',
  'Feedback', 'Podcast', 'Copyright', 'Version', 'Release', 'Tracks', 'Track', 'Original', 'Instrumental', 'Remix', 'Bass', 'Club', 'Dance',
  'Electronic', 'Classical', 'Folk', 'Blues', 'Metal', 'Reggae', 'Soul', 'Funk', 'Country', 'Latino', 'Hip-hop', 'Rap', 'Indie', 'Ambient',
  'Lounge', 'Live', 'Smart', 'Notification', 'Information', 'Collaborative', 'Contact', 'Exclusive', 'Format', 'Codec', 'Bitrate', 'Mono',
  'Stereo', 'Preamp', 'Gapless', 'Audio', 'Video', 'Online', 'Hotspot', 'Bluetooth', 'Chromecast', 'AirPlay', 'Spotify', 'Apple Music', 'YouTube',
  'Inter', 'SIL OFL 1.1', 'FAAD2', 'FAAC', 'Ultra HD', 'Dolby', 'Hi-Res', 'Plus', 'Family', 'Duo', 'Student') | ForEach-Object { [void]$sameOk.Add($_) }
function Test-SameOk([string]$v) {
    $t = $v.Trim()
    $t -eq '' -or $sameOk.Contains($t) -or $t -notmatch '\p{L}{3,}' -or $t -match '^[%{}\d\s\p{P}\p{S}A-Z]+$' -or $t -match '^(%\S+|\{\d\})(\s|$)'
}
# The placeholders of a value, sorted: printf (%s, %1$d, %lld, %@), .NET ({0}), Qt (%1, %n).
function Get-Holders([string]$v) {
    $v = $v -replace '%%', ''
    # Go's %[2]d and printf's %2$d name an argument: the kind counts, not the order.
    @([regex]::Matches($v, '%(\d+\$|\[\d+\])?(?:lld|ld|hhd|d|i|s|@|f|g|u|x|v|q)|%\d+|%n|\{\d+(?::[^}]*)?\}') |
        ForEach-Object { ($_.Value -replace '\d+\$|\[\d+\]', '') -replace '^%(\d+)$', '%#$1' -replace ':[^}]*\}', '}' } | Sort-Object) -join ' '
}
$british = '\b(catalogue|colour|favourite|behaviour|organise|organised|recognise|cancelled|cancelling|centre|analyse|licence|travelled|grey|programme|realise|utilise|customise|minimise|maximise|optimise|prioritise|summarise|synchronise|labelled|modelling|honour|neighbour)\b'
# The old name, and assistant products' names (kept encoded, so this file names none of them).
$forbidden = '\b(OpenDeezer|' + [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('Q2xhdWRlfEFudGhyb3BpY3xDaGF0R1BUfE9wZW5BSXxDb3BpbG90fEdlbWluaQ==')) + ')\b'
# The one credit line names the project this one is based on, with its author.
# The name found, or nothing.
function Get-Forbidden([string]$v) { if ($v -match $forbidden -and -not ($Matches[1] -eq 'OpenDeezer' -and $v -match 'Cycl0o0')) { $Matches[1] } }
# Every value of a translation against its English: placeholders, empty, English left in.
function Test-Values([string]$name, $en, $tr, [string]$lang) {
    foreach ($k in @($tr.Keys)) {
        if (-not $en.Contains($k)) { continue }
        $e = [string]$en[$k]; $t = [string]$tr[$k]
        if ($t.Trim() -eq '' -and $e.Trim() -ne '') { Add-Problem "$name ${lang}: empty: $k"; continue }
        # a form for one exact number may spell it out ("one track", Windows' Tracks_One)
        $spelled = $k -match '_(Zero|One|Two)$' -and (Get-Holders $t) -eq ''
        if ((Get-Holders $e) -ne (Get-Holders $t) -and -not $spelled) { Add-Problem "$name ${lang}: placeholders differ in ${k}: '$e' / '$t'" }
        if ($lang -ne 'en' -and $t -ceq $e -and -not (Test-SameOk $e)) { Add-Problem "$name ${lang}: still English: $k '$e'" }
        if ($bad = Get-Forbidden $t) { Add-Problem "$name ${lang}: names ${bad}: $k" }
    }
}
function Test-English([string]$name, $en) {
    foreach ($k in @($en.Keys)) {
        $e = [string]$en[$k]
        if ($e -match $british) { Add-Problem "${name}: British spelling '$($Matches[1])': $k" }
        if ($bad = Get-Forbidden $e) { Add-Problem "${name}: names ${bad}: $k" }
    }
}
function Test-Forms([string]$name, [string]$lang, [string]$key, [string[]]$have) {
    if (-not $cldr.ContainsKey($lang)) { return }
    $need = $cldr[$lang] -split ' '
    $may = if ($cldrMay.ContainsKey($lang)) { $cldrMay[$lang] -split ' ' } else { @() }
    foreach ($q in $need) { if ($have -notcontains $q) { Add-Problem "$name ${lang}: plural $key lacks '$q'" } }
    foreach ($q in $have) { if ($need -notcontains $q -and $may -notcontains $q) { $notes.Add("note $name ${lang}: plural $key has '$q', which the language does not use") } }
}

# Android: strings (decoded), plurals by quantity.
function Read-Android([string]$path) {
    $text = Get-Text $path
    $s = [ordered]@{}; $p = @{}
    foreach ($m in [regex]::Matches($text, '<string name="([^"]+)"(?![^>]*translatable="false")[^>]*>(.*?)</string>', 'Singleline')) {
        $s[$m.Groups[1].Value] = [Net.WebUtility]::HtmlDecode($m.Groups[2].Value) -replace "\\'", "'"
    }
    foreach ($m in [regex]::Matches($text, '<plurals name="([^"]+)"[^>]*>(.*?)</plurals>', 'Singleline')) {
        $items = [ordered]@{}
        foreach ($i in [regex]::Matches($m.Groups[2].Value, '<item quantity="(\w+)">(.*?)</item>', 'Singleline')) { $items[$i.Groups[1].Value] = [Net.WebUtility]::HtmlDecode($i.Groups[2].Value) -replace "\\'", "'" }
        $p[$m.Groups[1].Value] = $items
    }
    @{ s = $s; p = $p }
}
$andEn = Read-Android (Join-Path $res 'values/strings.xml')
Test-English 'Android' $andEn.s
foreach ($dir in Get-ChildItem $res -Directory -Filter 'values-*' | Where-Object { Test-Path (Join-Path $_.FullName 'strings.xml') }) {
    $lang = Get-Lang $dir.Name
    $a = Read-Android (Join-Path $dir.FullName 'strings.xml')
    Test-Values 'Android' $andEn.s $a.s $lang
    foreach ($k in $a.p.Keys) {
        Test-Forms 'Android' $lang $k @($a.p[$k].Keys)
        if ($andEn.p.ContainsKey($k)) {
            $want = Get-Holders ($andEn.p[$k]['other'])
            foreach ($q in $a.p[$k].Keys) {
                $h = Get-Holders $a.p[$k][$q]
                # a form for one exact number may spell it out ("one track")
                if ($h -ne $want -and -not (($q -in 'zero', 'one', 'two') -and $h -eq '')) { Add-Problem "Android ${lang}: placeholders differ in $k/${q}: '$($a.p[$k][$q])'" }
            }
        }
    }
}
foreach ($k in $andEn.p.Keys) { Test-Forms 'Android' 'en' $k @($andEn.p[$k].Keys) }

# Windows: values by key; Key_One ... are a noun's plural forms.
$winEnPairs = Read-Pairs (Join-Path $win 'en-US/Resources.resw') $reswPattern
Test-English 'Windows' $winEnPairs
foreach ($dir in Get-ChildItem $win -Directory | Where-Object Name -ne 'en-US') {
    $lang = Get-Lang $dir.Name
    $pairs = Read-Pairs (Join-Path $dir.FullName 'Resources.resw') $reswPattern
    Test-Values 'Windows' $winEnPairs $pairs $lang
    foreach ($g in @($pairs.Keys | Where-Object { $_ -match '_(Zero|One|Two|Few|Many|Other)$' } | Group-Object { $_ -replace '_(Zero|One|Two|Few|Many|Other)$', '' })) {
        if (-not $winPlurals.Contains($g.Name)) { continue }
        Test-Forms 'Windows' $lang $g.Name @($g.Group | ForEach-Object { ($_ -replace '^.*_', '').ToLowerInvariant() })
    }
}
foreach ($n in $winPlurals) {
    Test-Forms 'Windows' 'en' $n @($winEnPairs.Keys | Where-Object { $_ -match "^${n}_(Zero|One|Two|Few|Many|Other)$" } | ForEach-Object { ($_ -replace '^.*_', '').ToLowerInvariant() })
}

# GNOME: msgstr against msgid; no fuzzy entry; nplurals forms on each plural.
foreach ($f in Get-ChildItem $po -Filter '*.po') {
    $text = (Get-Text $f.FullName) -replace '"\r?\n"', ''
    $lang = Get-Lang $f.Name
    if ($text -match '(?m)^#,.*\bfuzzy\b') { Add-Problem "GNOME ${lang}: fuzzy entries (msgfmt drops them)" }
    $en = [ordered]@{}; $tr = [ordered]@{}
    foreach ($m in [regex]::Matches($text, '(?m)^msgid "((?:[^"\\]|\\.)*)"\r?\n(?:msgid_plural "((?:[^"\\]|\\.)*)"\r?\n)?((?:msgstr(?:\[\d\])? "(?:[^"\\]|\\.)*"\r?\n?)+)')) {
        $id = $m.Groups[1].Value
        if ($id -eq '') { continue }
        $strs = @([regex]::Matches($m.Groups[3].Value, 'msgstr(?:\[\d\])? "((?:[^"\\]|\\.)*)"') | ForEach-Object { $_.Groups[1].Value })
        if ($m.Groups[2].Success) {
            $np = if ($text -match 'nplurals=(\d)') { [int]$Matches[1] } else { 2 }
            if ($strs.Count -ne $np) { Add-Problem "GNOME ${lang}: plural '$id' has $($strs.Count) forms, the header says $np" }
            $want = Get-Holders $m.Groups[2].Value
            foreach ($s in $strs) { if ($s -ne '' -and (Get-Holders $s) -ne $want -and (Get-Holders $s) -ne '') { Add-Problem "GNOME ${lang}: placeholders differ in plural '$id': '$s'" } }
            if (@($strs | Where-Object { $_ -eq '' }).Count) { Add-Problem "GNOME ${lang}: empty plural form: $id" }
        } else {
            $en[$id] = $id; $tr[$id] = $strs[0]
        }
    }
    Test-Values 'GNOME' $en $tr $lang
}

# KDE: no unfinished entry; each translation's placeholders as its source's.
foreach ($f in Get-ChildItem (Join-Path $Root 'gui/kde/i18n') -Filter '*.ts') {
    $xml = Get-Text $f.FullName
    $lang = Get-Lang $f.Name
    if ($xml -match 'type="unfinished"') { Add-Problem "KDE ${lang}: unfinished entries" }
    $en = [ordered]@{}; $tr = [ordered]@{}
    foreach ($m in [regex]::Matches($xml, '<message>\s*(?:<location[^>]*/>\s*)*<source>(.*?)</source>\s*(?:<comment>.*?</comment>\s*)?<translation>(.*?)</translation>', 'Singleline')) {
        $k = [Net.WebUtility]::HtmlDecode($m.Groups[1].Value)
        $en[$k] = $k; $tr[$k] = [Net.WebUtility]::HtmlDecode($m.Groups[2].Value)
    }
    Test-Values 'KDE' $en $tr $lang
}

# macOS: Localizable.strings by key, and the .stringsdict plurals.
function Read-Strings([string]$path) {
    $map = [ordered]@{}
    foreach ($m in [regex]::Matches((Get-Text $path), '(?m)^"((?:[^"\\]|\\.)*)"\s*=\s*"((?:[^"\\]|\\.)*)"\s*;')) { $map[$m.Groups[1].Value] = $m.Groups[2].Value }
    $map
}
$macEn = Read-Strings (Join-Path $macRes 'en.lproj/Localizable.strings')
Test-English 'macOS' $macEn
foreach ($dir in Get-ChildItem $macRes -Directory -Filter '*.lproj' | Where-Object Name -ne 'en.lproj') {
    Test-Values 'macOS' $macEn (Read-Strings (Join-Path $dir.FullName 'Localizable.strings')) (Get-Lang $dir.Name)
}
function Read-Dict([string]$path) {
    $out = @{}
    if (-not (Test-Path $path)) { return $out }
    $x = [xml](Get-Text $path)
    $top = $x.plist.dict
    for ($i = 0; $i -lt $top.ChildNodes.Count; $i += 2) {
        $key = $top.ChildNodes[$i].InnerText
        $forms = @{}
        foreach ($d in $top.ChildNodes[$i + 1].SelectNodes('dict')) {
            for ($j = 0; $j -lt $d.ChildNodes.Count; $j += 2) {
                $n = $d.ChildNodes[$j].InnerText
                if ($n -in 'zero', 'one', 'two', 'few', 'many', 'other') { $forms[$n] = $d.ChildNodes[$j + 1].InnerText }
            }
        }
        $out[$key] = $forms
    }
    $out
}
$dictEn = Read-Dict (Join-Path $macRes 'en.lproj/Localizable.stringsdict')
foreach ($dir in Get-ChildItem $macRes -Directory -Filter '*.lproj' | Where-Object Name -ne 'en.lproj') {
    $lang = Get-Lang $dir.Name
    $d = Read-Dict (Join-Path $dir.FullName 'Localizable.stringsdict')
    foreach ($k in $dictEn.Keys) { if (-not $d.ContainsKey($k)) { Add-Problem "macOS ${lang}: stringsdict lacks $k" } }
    foreach ($k in $d.Keys) {
        Test-Forms 'macOS' $lang $k @($d[$k].Keys)
        $want = if ($dictEn.ContainsKey($k)) { Get-Holders $dictEn[$k]['other'] } else { $null }
        foreach ($q in $d[$k].Keys) { $h = Get-Holders $d[$k][$q]; if ($want -ne $null -and $h -ne $want -and -not ($q -in 'zero', 'one', 'two' -and $h -eq '')) { Add-Problem "macOS ${lang}: placeholders differ in $k/${q}" } }
    }
}

# iOS: the string catalog: every key translated in each language the catalog lists, with the
# English's placeholders, and the plural variations each language needs.
$xc = Get-Content (Join-Path $Root 'gui/ios/Resources/Localizable.xcstrings') -Raw | ConvertFrom-Json -AsHashtable
$xcLangs = @{}
foreach ($k in $xc.strings.Keys) { $loc = $xc.strings[$k].localizations; if ($loc) { foreach ($l in $loc.Keys) { $xcLangs[$l] = 1 } } }
$xcLangs.Remove('en')
$xcEn = [ordered]@{}
foreach ($k in $xc.strings.Keys) {
    $e = $xc.strings[$k]
    if ($e.shouldTranslate -eq $false) { continue }
    $loc = $e.localizations
    $enUnit = if ($loc -and $loc.en -and $loc.en.stringUnit) { $loc.en.stringUnit.value } else { $k }
    $xcEn[$k] = $enUnit
    foreach ($l in $xcLangs.Keys) {
        $lang = Get-Lang $l
        $t = if ($loc) { $loc[$l] } else { $null }
        if (-not $t) { Add-Problem "iOS ${lang}: missing $k"; continue }
        if ($t.variations -and $t.variations.plural) {
            Test-Forms 'iOS' $lang $k @($t.variations.plural.Keys)
            continue
        }
        if (-not $t.stringUnit) { continue }
        $v = $t.stringUnit.value
        if ($t.stringUnit.state -ne 'translated') { Add-Problem "iOS ${lang}: not translated: $k" }
        if ((Get-Holders $enUnit) -ne (Get-Holders $v)) { Add-Problem "iOS ${lang}: placeholders differ in ${k}: '$v'" }
        if ($v -ceq $enUnit -and -not (Test-SameOk $enUnit)) { Add-Problem "iOS ${lang}: still English: $k" }
    }
}
Test-English 'iOS' $xcEn

# The web remote's dictionary: each language has every key, with the English's placeholders.
$html = Get-Text (Join-Path $Root 'internal/control/webui/remote.html')
$rem = @{}
foreach ($m in [regex]::Matches($html, '(?m)^\s*([a-z]{2}(?:_[A-Z]{2})?): \{(.*)\},?\s*$')) {
    $map = [ordered]@{}
    foreach ($p in [regex]::Matches($m.Groups[2].Value, '(\w+):"((?:[^"\\]|\\.)*)"')) { $map[$p.Groups[1].Value] = $p.Groups[2].Value }
    $rem[$m.Groups[1].Value] = $map
}
if ($rem.ContainsKey('en')) {
    Test-English 'web remote' $rem['en']
    foreach ($l in $rem.Keys | Where-Object { $_ -ne 'en' }) {
        foreach ($k in $rem['en'].Keys) { if (-not $rem[$l].Contains($k)) { Add-Problem "web remote ${l}: missing $k" } }
        Test-Values 'web remote' $rem['en'] $rem[$l] (Get-Lang $l)
    }
}

# The engine's catalog: placeholders, plural forms, English left in.
$engEn = Get-Content (Join-Path $Root 'internal/i18n/locales/en.json') -Raw | ConvertFrom-Json -AsHashtable
Test-English 'engine' $engEn
foreach ($f in Get-ChildItem (Join-Path $Root 'internal/i18n/locales') -Filter '*.json' | Where-Object Name -ne 'en.json') {
    $lang = Get-Lang $f.Name
    $tr = Get-Content $f.FullName -Raw | ConvertFrom-Json -AsHashtable
    $single = [ordered]@{}; $singleEn = [ordered]@{}
    foreach ($k in $tr.Keys) { if ($k -notmatch '\|') { $single[$k] = $tr[$k]; if ($engEn.ContainsKey($k)) { $singleEn[$k] = $engEn[$k] } } }
    Test-Values 'engine' $singleEn $single $lang
}

$problems
$notes
"text exit $([int]($problems.Count -gt 0))"
