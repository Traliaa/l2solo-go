#requires -Version 7.3
# Read-only report of completed bot releases matching a successful branch run by SHA.
[CmdletBinding()]
param([ValidateRange(1,10)][int]$Limit=6)
$ErrorActionPreference='Stop'
$uri='https://github.com/Traliaa/l2solo-go/actions?query=event%3Apush'
$page=Invoke-WebRequest -Uri $uri -TimeoutSec 23 -Headers @{'Cache-Control'='no-cache'}
$embedded=[regex]::Match($page.Content,'(?s)data-target="react-app.embeddedData">(.+?)</script>')
if(!$embedded.Success){throw 'Cannot read public runs'}
$data=$embedded.Groups[1].Value|ConvertFrom-Json -AsHashtable
$rows=@($data.payload.allWorkflowRunsRoute.workflowRuns|Where-Object {
    $_.name -eq 'check' -and $_.workflowFilePath -eq '.github/workflows/check.yml' -and
    $_.state.status -eq 'WORKFLOW_RUN_STATUS_COMPLETED' -and
    $_.state.conclusion -eq 'WORKFLOW_RUN_CONCLUSION_SUCCESS' -and $_.description.action -eq 'pushed'
})
function Get-BartzDuration([string]$Text) {
    if ($Text -notmatch '^(?:(\d+)h\s*)?(?:(\d+)m\s*)?(?:(\d+)s)?$' -or !$Text) {
        throw "Unknown timing $Text"
    }
    [timespan]::FromSeconds(([int]$Matches[1])*3600+([int]$Matches[2])*60+([int]$Matches[3]))
}
$prior=$null
$series=foreach ($run in ($rows |Sort-Object { $_.createdAt.timestamp })) {
    if($run.branch.title -ne 'main'){continue}
    $branch=$rows|Where-Object {
        $_.description.linkUrl -eq $run.description.linkUrl -and $_.branch.title -like 'bots/interlude-*' -and
        $_.createdAt.timestamp -lt $run.createdAt.timestamp
    }|Select-Object -First 1
    if(!$branch){continue}
    $m=Get-BartzDuration $run.timing.text
    $b=Get-BartzDuration $branch.timing.text
    $end=([datetimeoffset]$run.createdAt.timestamp).UtcDateTime.Add($m)
    $start=([datetimeoffset]$branch.createdAt.timestamp).UtcDateTime
    [pscustomobject]@{
        SHA=$run.description.linkText
        Branch=$branch.branch.title
        BranchCI=$b.ToString('c')
        MainCI=$m.ToString('c')
        StartUTC=$start.ToString('yyyy-MM-dd HH:mm:ss')
        EndUTC=$end.ToString('yyyy-MM-dd HH:mm:ss')
        Interval=if($null -ne $prior){($end-$prior).ToString('c')}else{$null}
        Run=$run.runUrl
    }
    $prior=$end
}
if(!$series){throw 'No matching completed pairs in current window'}
$series|Select-Object -Last $Limit
