#requires -Version 7.3
# Read local reflogs and successful Actions snapshots. No push or live game access.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Repo,
    [Parameter(Mandatory)][string]$FirstBranch,
    [Parameter(Mandatory)][string]$SecondBranch,
    [Parameter(Mandatory)][string]$FirstLog,
    [Parameter(Mandatory)][string]$SecondLog
)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
$tempo=@(& (Join-Path $PSScriptRoot 'Get-BartzTempo.ps1') -Limit 10)
function Read-BartzCycle([string]$branch,[string]$logpath) {
    if($branch -notmatch '^bots/interlude-[A-Za-z0-9._-]+$'){throw 'Invalid integration branch'}
    $sha=& git -C $Repo rev-parse --verify "refs/heads/$branch"
    if($LASTEXITCODE -or !$sha){throw 'Missing local branch'}
    $history=@(& git -C $Repo reflog show --date=unix '--format=%gD %gs' "refs/heads/$branch")
    if($LASTEXITCODE -or !$history.Count -or $history[-1] -notmatch '@\{([0-9]+)\} branch: Created from '){throw 'Missing original local reflog'}
    $begin=[datetimeoffset]::FromUnixTimeSeconds([long]$Matches[1]).UtcDateTime
    $records=@($tempo|Where-Object {$_.Branch -ceq $branch -and $_.SHA -match '^[a-f0-9]{7,40}$' -and $sha.StartsWith($_.SHA)})
    if ($records.Count -ne 1){throw "Expected one successful branch/main pair for $branch at $sha"}
    $job=$records[0]
    $log=Get-Item -LiteralPath $logpath
    $lines=Get-Content -LiteralPath $log.FullName
    if ($lines[-1] -cne 'PASS' -or ($lines -match '^\s*--- FAIL:')){throw 'Regression log incomplete'}
    $matrix=& git -C $Repo show "$($sha):internal/interlude/world_bartz_matrix_test.go"
    if($LASTEXITCODE){throw 'No matrix at SHA'}
    $block=[regex]::Match(($matrix -join "\n"),'(?s)for _, scenario := range \[\]string\{(.*?)\}\s*\{').Groups[1].Value
    $expected=@([regex]::Matches($block,'"([A-Za-z0-9_+=]+)"')|ForEach-Object {$_.Groups[1].Value})
    $actual=@(foreach($line in $lines){if($line -cmatch '^\s+--- PASS: TestBartzPostgresMatrix/(\S+) '){$Matches[1]}})
    if(!$expected.Count -or (Compare-Object $actual $expected -CaseSensitive)){throw 'Matrix names mismatch'}
    $ciStart=([datetime]$job.StartUTC)
    $ciEnd=([datetime]$job.EndUTC)
    $local=$log.LastWriteTimeUtc
    if ($local -lt $begin -or $local -gt $ciStart){throw 'Log outside the expected interval'}
    $checks=([timespan]::Parse($job.BranchCI))+([timespan]::Parse($job.MainCI))
    [pscustomobject]@{
        SHA=$job.SHA; Start=$begin; Local=$local; BranchCIStart=$ciStart; End=$ciEnd
        Cases=$actual.Count; LocalToCI=($ciStart-$local); Checks=$checks
        BetweenChecks=($ciEnd-$ciStart-$checks); Full=($ciEnd-$begin)
    }
}
$a=Read-BartzCycle $FirstBranch $FirstLog
$b=Read-BartzCycle $SecondBranch $SecondLog
if($b.Start -lt $a.Local.AddSeconds(-1) -or $b.BranchCIStart -lt $a.End){throw 'Check sequencing'}
$a
$b
[pscustomobject]@{
    Combined=$b.End-$a.Start; SuccessInterval=$b.End-$a.End
    Overlap=if ($a.End -gt $b.Start){$a.End-$b.Start}else{[timespan]::Zero}
    Gap=if ($b.Start -gt $a.End){$b.Start-$a.End}else{[timespan]::Zero}
    PreviousCIWaitSeconds=[math]::Max(0,[math]::Round(($a.End-$b.Local).TotalSeconds))
}
