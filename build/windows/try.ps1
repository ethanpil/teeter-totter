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

$p = Start-Process "$dir\teeter-totter.exe" -PassThru
$null = $p.Handle
Start-Sleep 15
if ($p.HasExited) { throw "the app stopped by itself with code $($p.ExitCode)" }
if (-not $p.CloseMainWindow()) { $p.Kill(); throw "the app has no window" }
if (-not $p.WaitForExit(20000)) { $p.Kill(); throw "the app did not close" }

Run "$dir\uninstall.exe" "/S"
Start-Sleep 5 # the uninstaller goes on in a copy of itself
if (Test-Path "$dir\teeter-totter.exe") { throw "the uninstaller left the program" }
