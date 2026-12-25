# Tries both packages as people use them: installs the program over an older
# copy, checks, starts and uninstalls it, then does the same with the zip:
#   build/windows/try.ps1 <setup.exe> <portable.zip>
# Only for a computer without Teeter Totter, such as a build server.
param([Parameter(Mandatory)][string]$Setup, [Parameter(Mandatory)][string]$Portable)
$ErrorActionPreference = "Stop"
$installed = "$env:LOCALAPPDATA\Programs\Teeter Totter"
$userData = "$env:LOCALAPPDATA\Teeter Totter"
$shortcut = "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Teeter Totter.lnk"
$entry = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\TeeterTotter"
if ((Test-Path $installed) -or (Test-Path $userData)) { throw "Teeter Totter is on this computer already" }

function Run($file, $arguments) {
    $p = Start-Process $file -ArgumentList $arguments -PassThru
    $null = $p.Handle # otherwise ExitCode stays empty
    if (-not $p.WaitForExit(180000)) { $p.Kill(); throw "$file did not finish" }
    if ($p.ExitCode -ne 0) { throw "$file returned $($p.ExitCode)" }
}

function Check($what, $holds) { if (-not $holds) { throw "not so: $what" } }

# StartAndClose opens the window, waits for the page and closes it again.
function StartAndClose($exe, $log) {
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
    $p = Start-Process $exe -PassThru
    $null = $p.Handle
    WaitFor "window" { $p.MainWindowHandle -ne 0 }
    WaitFor "page" { (Test-Path $log) -and (Select-String -Quiet -SimpleMatch "page loaded" $log) }
    Start-Sleep 5
    if ($p.HasExited) { Fail "the app stopped by itself with code $($p.ExitCode)" }
    $null = $p.CloseMainWindow()
    if (-not $p.WaitForExit(20000)) { Fail "the app did not close" }
}

# What an older copy leaves behind.
$model = "$userData\models\test\model.onnx"
$null = New-Item -ItemType Directory -Force (Split-Path $model)
Set-Content $model "a downloaded model"
Set-Content "$userData\settings.json" '{"theme":"dark"}'
Run $Setup "/S"
Set-Content "$installed\of-an-older-version.dll" "old"

Run $Setup "/S"
Check "an update removes old program files" (-not (Test-Path "$installed\of-an-older-version.dll"))
Check "version of the program" ((Get-Item $Setup).VersionInfo.ProductVersion.Trim() -eq (Get-Item "$installed\teeter-totter.exe").VersionInfo.ProductVersion.Trim())
Check "entry in the list of apps" ((Get-ItemProperty $entry).DisplayVersion -eq (Get-Item $Setup).VersionInfo.ProductVersion.Trim())
Check "Start menu" (Test-Path $shortcut)
Run "$installed\teeter-totter.exe" "-self-test"
StartAndClose "$installed\teeter-totter.exe" "$userData\log.txt"

Run "$installed\uninstall.exe" "/S"
$clock = [Diagnostics.Stopwatch]::StartNew() # the uninstaller goes on in a copy of itself
while ((Test-Path $entry) -and $clock.Elapsed.TotalSeconds -lt 60) { Start-Sleep -Milliseconds 200 }
Start-Sleep 2
foreach ($gone in $installed, $shortcut, $entry) { Check "$gone is removed" (-not (Test-Path $gone)) }
Check "models are kept" (Test-Path $model)
Check "settings are kept" ((Get-Content -Raw "$userData\settings.json" | ConvertFrom-Json).theme -eq "dark")
"Installing, updating and uninstalling: ok"

# The zip, in a folder with a name such as people have.
$before = (Get-Item "$userData\log.txt").Length
$folder = "$env:TEMP\Zo$([char]0xEB) $([char]0x540D)$([char]0x524D)"
Expand-Archive $Portable $folder
$app = "$folder\Teeter Totter"
Run "$app\teeter-totter.exe" "-self-test"
StartAndClose "$app\teeter-totter.exe" "$app\data\log.txt"
Check "the zip keeps its data beside itself" ((Get-Item "$userData\log.txt").Length -eq $before)
"Without installing: ok"
