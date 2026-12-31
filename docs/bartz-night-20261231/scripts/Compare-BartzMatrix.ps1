#requires -Version 7.3
# Compare two successful, isolated runs by exact scenario name. Read only.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Previous,
    [Parameter(Mandatory)][string]$Current
)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
function Read-BartzRun([string]$path) {
    $file=Get-Item -LiteralPath $path
    $rows=Get-Content -LiteralPath $file.FullName
    if ($rows[-1] -cne 'PASS' -or ($rows -cmatch '^\s*--- FAIL:')) {throw 'Expected a successful, complete log'}
    $started=[Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    $durations=[Collections.Generic.Dictionary[string,double]]::new([StringComparer]::Ordinal)
    foreach ($row in $rows) {
        if ($row -cmatch '^=== RUN\s+TestBartzPostgresMatrix/(\S+)$') {
            if (!$started.Add($Matches[1])) {throw 'Duplicate scenario start'}
        } elseif ($row -cmatch '^\s+--- PASS: TestBartzPostgresMatrix/(\S+) \(([0-9.]+)s\)$') {
            $durations.Add($Matches[1],[double]::Parse($Matches[2],[Globalization.CultureInfo]::InvariantCulture))
        }
    }
    if (!$started.Count -or !$started.SetEquals($durations.Keys)) {throw 'Missing, skipped or unexpected scenarios'}
    return $durations
}
function Get-BartzMedian([double[]]$values) {
    [array]::Sort($values)
    $n=$values.Count
    ($values[($n-1) -shr 1]+$values[$n -shr 1])/2
}
$before=Read-BartzRun $Previous
$after=Read-BartzRun $Current
$common=@($before.Keys|Where-Object {$after.ContainsKey($_)})
if (!$common.Count) {throw 'No common scenarios'}
$old=Get-BartzMedian @($common|ForEach-Object {$before[$_]})
$new=Get-BartzMedian @($common|ForEach-Object {$after[$_]})
[pscustomobject]@{
    PreviousCases=$before.Count
    CurrentCases=$after.Count
    Common=$common.Count
    Added=@($after.Keys|Where-Object {!$before.ContainsKey($_)}|Sort-Object)
    Removed=@($before.Keys|Where-Object {!$after.ContainsKey($_)}|Sort-Object)
    PreviousMedianSeconds=$old
    CurrentMedianSeconds=$new
    MedianChangePercent=if($old -gt 0){[math]::Round(100*($new/$old-1),2)}
}
