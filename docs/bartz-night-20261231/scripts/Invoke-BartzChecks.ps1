#requires -Version 7.3
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Repo,
    [ValidateSet('Focused','Full','Both')][string]$Mode = 'Both',
    [string[]]$Cases = @('COACH','ESCORT','AFTER','AFTER+BID'),
    [ValidateRange(1,3)][int]$Parallel = 3
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path -LiteralPath $Repo).Path
if (!(Test-Path -LiteralPath "$root/internal/interlude/world_bartz_matrix_test.go") -or
    !(Select-String -LiteralPath "$root/go.mod" -Pattern '^module l2solo\s*$' -Quiet)) {
    throw "Expected a l2solo worktree with the Bartz matrix"
}
$dir = Join-Path ([IO.Path]::GetTempPath()) ("bartz-check-" + [guid]::NewGuid().ToString('N'))
$bin = Join-Path $dir 'check.exe'
$envBefore = $env:PATH
$matrixBefore = $env:TEST_BARTZ_MATRIX
$elapsed = [Diagnostics.Stopwatch]::StartNew()
$toolRoot = "$env:TEMP/bartz-go12610"
foreach ($path in @("$toolRoot/go/bin","$toolRoot/pg1712/bin")) {
    if (Test-Path -LiteralPath $path) { $env:PATH = $path + [IO.Path]::PathSeparator + $env:PATH }
}
function Invoke-BartzSuite([string]$stage, [string[]]$options) {
    $log = Join-Path $dir "$stage.log"
    $start = $elapsed.Elapsed.TotalSeconds
    & $bin '-test.timeout=600s' '-test.v' "-test.parallel=$Parallel" @options *> $log
    $code = $LASTEXITCODE
    $passed = @(Select-String -LiteralPath $log -CaseSensitive -Pattern '--- PASS: TestBartzPostgresMatrix/([^ ]+) ' |
        ForEach-Object { $_.Matches[0].Groups[1].Value })
    if ($code -ne 0 -or !$passed.Count -or !(Select-String -LiteralPath $log -Pattern '^PASS$' -Quiet)) {
        throw "$stage failed or skipped. Inspect $log"
    }
    if ($stage -eq 'Focused') {
        foreach ($case in $Cases) {
            if ($case -cnotin $passed) { throw "Scenario did not pass: $case. Inspect $log" }
        }
    } else {
        $src = Get-Content -Raw -LiteralPath "$root/internal/interlude/world_bartz_matrix_test.go"
        $block = [regex]::Match($src, '(?s)for _, scenario := range \[\]string\{(.*?)\}\s*\{').Groups[1].Value
        $expected = @([regex]::Matches($block, '"([A-Za-z0-9_+=]+)"') | ForEach-Object { $_.Groups[1].Value })
        if ($expected.Count -lt 33 -or $passed.Count -ne $expected.Count -or
            (Compare-Object -ReferenceObject $expected -DifferenceObject $passed -CaseSensitive)) {
            throw "Incomplete regression run. Inspect $log"
        }
    }
    [pscustomobject]@{Stage=$stage; Cases=$passed.Count; Seconds=[math]::Round($elapsed.Elapsed.TotalSeconds-$start,2); Log=$log}
}
Push-Location -LiteralPath $root
try {
    foreach ($entry in Get-ChildItem Env:) {
        if ($entry.Name -match '^(TEST_|L2SOLO_|PG(HOST|PORT|SERVICE|DATABASE|USER|PASSWORD|PASSFILE)|DATABASE_URL$)' -and
            $entry.Name -ne 'TEST_BARTZ_MATRIX') { throw "Use a clean shell without $($entry.Name)" }
    }
    $null = New-Item -ItemType Directory -Path $dir
    $env:TEST_BARTZ_MATRIX = '1'
    & go test -c -o $bin ./internal/interlude
    if ($LASTEXITCODE) { throw 'Test compilation failed' }
    Set-Location -LiteralPath "$root/internal/interlude"
    if ($Mode -ne 'Full') {
        $filter = ($Cases | ForEach-Object { [regex]::Escape($_) }) -join '|'
        Invoke-BartzSuite 'Focused' @('-test.run=^TestBartzPostgresMatrix$/^(' + $filter + ')$')
    }
    if ($Mode -ne 'Focused') { Invoke-BartzSuite 'Full' @() }
} finally {
    Pop-Location
    $env:PATH = $envBefore
    $env:TEST_BARTZ_MATRIX = $matrixBefore
    if (Test-Path -LiteralPath $bin) { Remove-Item -LiteralPath $bin }
    Write-Host ("Total {0:N2} seconds" -f $elapsed.Elapsed.TotalSeconds)
}
