#requires -Version 7.3
# One read-only snapshot. An empty result, HTTP error or format change never counts as success.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Repo,
    [Parameter(Mandatory)][ValidatePattern('^(main|bots/[a-zA-Z0-9._-]+)$')][string]$Branch,
    [ValidatePattern('^(HEAD|[a-fA-F0-9]{7,40})$')][string]$Revision = 'HEAD'
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path -LiteralPath $Repo).Path
$sha = & git -C $root rev-parse --verify "$Revision^{commit}"
if ($LASTEXITCODE -ne 0 -or $sha -notmatch '^[0-9a-f]{40}$') { throw 'Expected a local commit' }
$path = '/Traliaa/l2solo-go'
$query = [uri]::EscapeDataString("branch:$Branch event:push")
$page = Invoke-WebRequest -Uri "https://github.com$path/actions?query=$query" -TimeoutSec 22 -Headers @{'Cache-Control'='no-cache'}
$embedded = [regex]::Match($page.Content,'(?s)data-target="react-app.embeddedData">(.+?)</script>')
if (!$embedded.Success) { throw 'Cannot read the public workflows page' }
$state = $embedded.Groups[1].Value | ConvertFrom-Json -AsHashtable
$rows = @($state.payload.allWorkflowRunsRoute.workflowRuns | Where-Object {
    $_.name -eq 'check' -and $_.workflowFilePath -eq '.github/workflows/check.yml' -and
    $_.description.linkUrl -eq "$path/commit/$sha" -and $_.branch.name -eq "refs/heads/$Branch" -and
    $_.description.action -eq 'pushed'
})
if (!$rows.Count) { throw 'No exact push found on the current page. Check the commit, branch and workflow.' }
$run = $rows[0]
$success = $run.state.status -eq 'WORKFLOW_RUN_STATUS_COMPLETED' -and
    $run.state['conclusion'] -eq 'WORKFLOW_RUN_CONCLUSION_SUCCESS'
[pscustomobject]@{
    Branch = $Branch
    SHA = $sha
    Run = $run.runUrl
    Status = $run.state.status
    Result = $run.state['conclusion']
    Duration = $run.timing.text
    Verified = $success
}
