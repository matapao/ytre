# Opens the Distribution installed in Dir as its Start menu entry, a link and a package file do, on a test port and with
# temporary data, and fails if a terminal, or any window but its own, shows. It runs on a computer made for the test alone.
param([Parameter(Mandatory)][string]$Distribution, [Parameter(Mandatory)][string]$Dir)
$ErrorActionPreference = 'Stop'
$identity = Get-Content -Raw "$Distribution\identity.json" | ConvertFrom-Json
. "$PSScriptRoot\terminals.ps1"
Start-Watch $identity
$program = "$Dir\$($identity.window).exe"

$data = Join-Path $env:RUNNER_TEMP "open-$([Guid]::NewGuid())"
$test = "-addr 127.0.0.1:4721 -data `"$data`""
function Mine { @(Get-CimInstance Win32_Process | Where-Object { $_.ProcessId -ne $PID -and $_.CommandLine -like "*$data*" }) }
function Wait-For($what, $script) {
    $until = (Get-Date).AddSeconds(60)
    while (-not (& $script)) {
        if ((Get-Date) -gt $until) { throw "$what did not come: $((Mine).CommandLine -join '; ')" }
        Start-Sleep -Milliseconds 250
    }
}
try {
    # A copy of the entry, with the test's port and data added to what it opens.
    $link = Join-Path $env:RUNNER_TEMP "$($identity.name).lnk"
    Copy-Item (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\$($identity.name).lnk") $link -Force
    $entry = (New-Object -ComObject WScript.Shell).CreateShortcut($link)
    if ($entry.TargetPath -ne $program -or $entry.Arguments -ne 'open' -or $entry.WindowStyle -ne 1) {
        throw "the entry opens $($entry.TargetPath) $($entry.Arguments), style $($entry.WindowStyle)"
    }
    $entry.Arguments += " $test"
    $entry.Save()
    Start-Process $link
    Wait-For 'the window' { (Mine).CommandLine -like '*--app=*' }

    $offers = @{ $identity.scheme = "$($identity.scheme):https://apps.example.invalid/probe.webapp"; $identity.files = "$Dir\icon.ico" }
    foreach ($key in $offers.Keys) {
        $command = (Get-Item "HKCU:\Software\Classes\$key\shell\open\command").GetValue('')
        if ($command -ne "`"$program`" open `"%1`"") { throw "$key opens $command" }
        $opened = Start-Process $program "open $test `"$($offers[$key])`"" -PassThru
        # What can't be offered is said in a message, which is no terminal.
        Wait-For "the end of $key" { $opened.Refresh(); $opened.HasExited -or $opened.MainWindowTitle -eq $identity.name }
        "$key opened, ended: $($opened.HasExited)"
    }
    $seen = @(Get-Terminals)
    if ($seen) { throw "a terminal: $($seen -join '; ')" }
    $windows = @(Get-Windows)
    $windows.About
    $other = @($windows | Where-Object { $_.Title -ne $identity.name })
    if ($other) { throw "another window: $($other.About -join '; ')" }
    "No terminal. The computer's own: $(@(Get-OtherTerminals) -join '; ')"
} finally {
    Mine | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
    Wait-For 'the end' { -not (Mine) }
}
