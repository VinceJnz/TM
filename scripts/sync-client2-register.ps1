# Build the file:// compatible browser copy of the Client2 review register.
[CmdletBinding()]
param([switch] $Check)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$source = Join-Path $root 'docs/client2/FEATURES.md'
$target = Join-Path $root 'client2/mockups/feature-register.js'
$views = Join-Path $root 'client1/views'
$fields = [ordered]@{
    'Area'='area'; 'Proposal'='phase'; 'Priority'='priority'; 'Client1'='carry'
    'Sources'='source'; 'Mockup'='coverage'; 'Screen'='screen'; 'Dependencies'='deps'
    'Access'='access'; 'API review'='api'; 'Requirements'='req'; 'Acceptance'='test'; 'Owner question'='question'
}
$records = [ordered]@{}
$index = @{}
$usedViews = @{}
$record = $null
foreach ($line in Get-Content -Encoding UTF8 -LiteralPath $source) {
    if ($line -match '^\| \[(C2-\d{3})\]') {
        $index[$Matches[1]] = $line
    } elseif ($line -match '^### (C2-\d{3}) . (.+)$') {
        $id = $Matches[1]
        if ($records.Contains($id)) { throw "Duplicate $id" }
        $record = [ordered]@{id=$id; title=$Matches[2]}
        $records[$id] = $record
    } elseif ($null -ne $record -and $line -match '^- \*\*(.+?)\*\* (.+)$') {
        $key = $fields[$Matches[1]]
        if (!$key -or $record.Contains($key)) { throw "Invalid field for $id in $line" }
        $record[$key] = $Matches[2]
    }
}
if (!$records.Count -or $records.Count -ne $index.Count) { throw 'Feature index and register differ' }
$empty = [string][char]0x2014
foreach ($r in $records.Values) {
    foreach ($key in $fields.Values) {
        if (!$r[$key]) { throw "Missing $key for $($r.id)" }
    }
    $row = "| [$($r.id)](#$($r.id.ToLowerInvariant())) | $($r.title) | $($r.area) | $($r.phase) | $($r.carry) | $($r.coverage) |"
    if ($index[$r.id] -cne $row) { throw "Update the index row for $($r.id)" }
    if ($r.source -ne $empty) {
        foreach ($name in $r.source.Split(' ')) {
            if (!(Test-Path -LiteralPath (Join-Path $views $name) -PathType Container)) { throw "Unknown Client1 view $name" }
            $usedViews[$name.Split('/')[0]] = $true
        }
    }
    if ($r.deps -ne $empty) {
        foreach ($dep in $r.deps -split ', ') {
            if (!$records.Contains($dep) -or $dep -eq $r.id) { throw "Invalid dependency $dep for $($r.id)" }
        }
    }
    if ($r.phase -notin 'Initial release','Later release','Longer term','Retired') { throw "Invalid release for $($r.id)" }
    if ($r.coverage -notin 'Interactive','Partial','Gap') { throw "Invalid mockup status for $($r.id)" }
}
foreach ($item in Get-ChildItem -Directory -LiteralPath $views) {
    if (!$usedViews[$item.Name]) { throw "Review the unmapped Client1 directory $($item.Name)" }
}
# One record per line keeps regenerated diffs easy to inspect.
$lines = foreach ($r in $records.Values) { ConvertTo-Json -InputObject $r -Depth 4 -Compress }
$output = "// Generated from docs/client2/FEATURES.md by scripts/sync-client2-register.ps1." + [char]10 +
    'window.client2Register = [' + [char]10 + ($lines -join (',' + [char]10)) + [char]10 + ']' + [char]10
if ($Check) {
    if (!(Test-Path -LiteralPath $target) -or ([IO.File]::ReadAllText($target) -replace '\r\n',"`n") -cne $output) {
        throw 'The browser register is out of date. Run scripts/sync-client2-register.ps1.'
    }
} else {
    [IO.File]::WriteAllText($target, $output, [Text.UTF8Encoding]::new($false))
}
Write-Output "Verified $($records.Count) features and $($usedViews.Count) Client1 view directories."
