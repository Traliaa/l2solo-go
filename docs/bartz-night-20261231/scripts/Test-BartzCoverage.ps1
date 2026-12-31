#requires -Version 7.3
# Check the source snapshot and Go file references. Existence isn't semantic coverage.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Repo,
    [Parameter(Mandatory)][string]$Sources,
    [ValidatePattern('^[0-9a-f]{7,40}$')][string]$Base
)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
$manifest=Join-Path $Repo 'docs/BARTZ_PORT.csv'
$rows=@(Import-Csv -LiteralPath $manifest)
$java=@(Get-ChildItem -LiteralPath $Sources -File -Filter '*.java')
if (!$java.Count -or (Compare-Object @($rows.source) @($java.Name) -CaseSensitive)) {
    throw 'Source inventory mismatch'
}
$go=@(& git -C $Repo ls-files -- '*.go')
if ($LASTEXITCODE -or !$go.Count) {throw 'Expected tracked Go files'}
$states=@{logic=0; partial=0; pending=0; excluded=0}
foreach($entry in $rows) {
    if($entry.status -cnotin $states.Keys) { throw "Invalid status $($entry.source)" }
    $states[$entry.status]++
    $path=Join-Path $Sources $entry.source
    if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $entry.sha256) {throw "Source changed $($entry.source)"}
    if($entry.status -notin 'partial','logic'){continue}
    if(!$entry.go){throw "No Go mapping for $($entry.source)"}
    foreach($part in ($entry.go -split '[,+]')){
        $name=$part.Trim()
        if(!$name.EndsWith('.go') -or !($go.Where({$_ -ceq $name -or $_.EndsWith('/'+$name,[StringComparison]::Ordinal)},'First').Count)) {
            throw "Check Go mapping for $($entry.source) ($name)"
        }
    }
}
$delta=@()
if ($Base) {
    $old=& git -C $Repo show "$($Base):docs/BARTZ_PORT.csv"
    if($LASTEXITCODE){throw 'Cannot read prior registry'}
    $index=@{}
    foreach($prev in ($old|ConvertFrom-Csv)){$index[$prev.source]=$prev.status}
    $delta=@(foreach($row in $rows){if($row.status -cne $index[$row.source]){"$($row.source) $($index[$row.source]) -> $($row.status)"}})
}
$total=$rows.Count-$states.excluded
if (!$total) {throw 'No compatible sources'}
[pscustomobject]@{
    VerifiedHashes=$java.Count
    Compatible=$total
    Logic=$states.logic
    Partial=$states.partial
    Pending=$states.pending
    Excluded=$states.excluded
    TouchedPercent=[math]::Round(100*($states.logic+$states.partial)/$total,2)
    ChangedStatuses=$delta
}
