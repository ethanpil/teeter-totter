# Installs the program, checks and starts it, and uninstalls it again:
#   build/windows/try.ps1 <setup.exe>
param([Parameter(Mandatory)][string]$Setup)
$ErrorActionPreference = "Stop"
$dir = "$env:LOCALAPPDATA\Programs\Teeter Totter"

function Run($file, $arguments) {
    $p = Start-Process $file -ArgumentList $arguments -PassThru
    $null = $p.Handle # otherwise ExitCode stays empty
    if (-not $p.WaitForExit(180000)) { $p.Kill(); throw "$file did not finish" }
    if ($p.ExitCode -ne 0) { throw "$file returned $($p.ExitCode)" }
}

Run $Setup "/S"
Run "$dir\teeter-totter.exe" "-self-test"

$log = "$env:LOCALAPPDATA\Teeter Totter\log.txt"
function Fail($problem) {
    if (-not $p.HasExited) { $p.Kill() }
    if (Test-Path $log) { Get-Content $log -Tail 40 }
    throw $problem
}
function WaitFor($what, [scriptblock]$there) {
    while (-not (& $there)) {
        if ($p.HasExited) { Fail "the app stopped by itself with code $($p.ExitCode)" }
        if ($clock.Elapsed.TotalSeconds -gt 90) { Fail "$what did not appear" }
        Start-Sleep -Milliseconds 200
        $p.Refresh()
    }
    "The $what was there after {0:n1} s" -f $clock.Elapsed.TotalSeconds
}

$clock = [Diagnostics.Stopwatch]::StartNew()
$p = Start-Process "$dir\teeter-totter.exe" -PassThru
$null = $p.Handle
WaitFor "window" { $p.MainWindowHandle -ne 0 }
WaitFor "page" { (Test-Path $log) -and (Select-String -Quiet -SimpleMatch "page loaded" $log) }
Start-Sleep 5
if ($p.HasExited) { Fail "the app stopped by itself with code $($p.ExitCode)" }
$null = $p.CloseMainWindow()
if (-not $p.WaitForExit(20000)) { Fail "the app did not close" }

Run "$dir\uninstall.exe" "/S"
Start-Sleep 5 # the uninstaller goes on in a copy of itself
if (Test-Path "$dir\teeter-totter.exe") { throw "the uninstaller left the program" }
