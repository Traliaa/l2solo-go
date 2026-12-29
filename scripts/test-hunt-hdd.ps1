#requires -Version 7.0
# Run from the repository in a new pwsh process. PG17 tools and Go must be on PATH.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Scratch,
    [string]$WalScratch,
    [switch]$RequireP99,
    [switch]$Recovery,
    [switch]$Supply,
    [ValidateSet('minute', 'long', '30m', '60m')][string]$Duration = '30m',
    [ValidateSet('24', '5000')][string]$Bots = '5000'
)
$ErrorActionPreference = 'Stop'
if ($Recovery -and ($Supply -or $RequireP99 -or $PSBoundParameters.ContainsKey("Duration"))) {
    throw "Recovery uses a dedicated follow-up of up to 3000 ticks"
}
$root = (Resolve-Path -LiteralPath $Scratch).Path
$run = Join-Path $root ("hunt-" + [guid]::NewGuid().ToString("N"))
$data = Join-Path $run 'data'
$walArgs = @()
if ($WalScratch) {
    $walRoot = (Resolve-Path -LiteralPath $WalScratch).Path
    $wal = Join-Path $walRoot ((Split-Path $run -Leaf) + "-wal")
    $walArgs = @("--waldir=$wal")
    Write-Output "Dedicated WAL directory $wal"
}
$pw = Join-Path $run 'password'
$log = Join-Path $run 'run.log'
$bin = Split-Path (Get-Command pg_ctl.exe -CommandType Application).Source
$ctl = Join-Path $bin 'pg_ctl.exe'
$init = Join-Path $bin 'initdb.exe'
if ((& $ctl --version) -notmatch 'PostgreSQL\) 17\.') { throw 'Expected PostgreSQL 17' }
$go = (Get-Command go.exe -CommandType Application).Source
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
$listener.Start()
try { $port = $listener.LocalEndpoint.Port } finally { $listener.Stop() }
if ($port -eq 5432) { throw 'Refusing standard PostgreSQL port' }

New-Item -ItemType Directory -Path $run | Out-Null
Write-Output "Temporary cluster and logs in $run"
$secret = [guid]::NewGuid().ToString("N")
$started = $false
$previous = @{}
$options = @{
    GOMAXPROCS = '2'
    TEST_BOT_P99_GATE = [string][int]$RequireP99.IsPresent
    TEST_BOT_SUPPLY = [string][int]$Supply.IsPresent
    TEST_BOT_HDD = '1'
    TEST_BOT_CPU = (Join-Path $run 'cpu.pprof')
    TEST_BOT_DURATION = $Duration
    TEST_BOT_CONTINUOUS = $Bots
    TEST_BOT_CONTINUOUS_DB = "postgres://siege:${secret}@127.0.0.1:$port/postgres?sslmode=disable"
}
$testName = "TestBotContinuous"
if ($Recovery) {
    $testName = "TestBotHuntRecovery"
    $options.TEST_BOT_RECOVERY_DB = $options.TEST_BOT_CONTINUOUS_DB
    $options.TEST_BOT_RECOVERY_SIZE = if ($PSBoundParameters.ContainsKey("Bots")) { $Bots } else { "9" }
    $options.L2SOLO_TEST_HUNT_PHASE = ""
}
Push-Location (Split-Path $PSScriptRoot)
try {
    [IO.File]::WriteAllText($pw, $secret)
    & $init -D $data -U siege -A scram-sha-256 "--pwfile=$pw" -E UTF8 --locale=C --wal-segsize=16 @walArgs
    if ($LASTEXITCODE) { throw 'initdb failed' }
    Remove-Item -LiteralPath $pw
    $flags = "-p $port -h 127.0.0.1 -c l2solo.hunt_fixture=on -c min_wal_size=256MB -c checkpoint_timeout=10min -c checkpoint_completion_target=0.95 -c wal_compression=pglz -c wal_buffers=16MB -c track_wal_io_timing=on"
    & $ctl -D $data -l (Join-Path $run 'postgres.log') -o $flags -w -t 120 start
    if ($LASTEXITCODE) { throw 'PostgreSQL startup failed' }
    $started = $true
    foreach ($key in $options.Keys) {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $options[$key])
    }
    & $go test -buildvcs=false -count=1 -timeout 120m -tags 'localdev botworldtest' ./internal/interlude -v -run ('^' + $testName + '$') *> $log
    $status = $LASTEXITCODE
    Get-Content -LiteralPath $log -Tail 10
    if ($status -or !(Select-String -LiteralPath $log -Quiet -Pattern ('^--- PASS: ' + $testName + ' '))) {
        throw "Hunt failed or skipped. See $log"
    }
} finally {
    Pop-Location
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
    if (Test-Path -LiteralPath $pw) { Remove-Item -LiteralPath $pw }
    if ($started) {
        & $ctl -D $data -m fast -w -t 120 stop
        if ($LASTEXITCODE) { throw "Check shutdown of $data" }
    }
}
