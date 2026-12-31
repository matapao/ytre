# Goes through a Distribution's Setup, and its removal, as a person does, by the buttons, and fails if anything else shows
# than the setup's own windows and, once it is done, the distribution's. A picture of each step is in Out. It runs on a
# computer made for the test alone.
param([Parameter(Mandatory)][string]$Distribution, [Parameter(Mandatory)][string]$Setup, [Parameter(Mandatory)][string]$Dir, [Parameter(Mandatory)][string]$Out)
$ErrorActionPreference = 'Stop'
$identity = Get-Content -Raw "$Distribution\identity.json" | ConvertFrom-Json
. "$PSScriptRoot\terminals.ps1"
Start-Watch $identity
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
New-Item -ItemType Directory -Force $Out | Out-Null

function Shot($name) {
    $b = [Windows.Forms.SystemInformation]::VirtualScreen
    $image = New-Object Drawing.Bitmap $b.Width, $b.Height
    $g = [Drawing.Graphics]::FromImage($image)
    $g.CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size)
    $image.Save((Join-Path $Out "$name.png"), [Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $image.Dispose()
}
function Wait-For($what, $script) {
    $until = (Get-Date).AddSeconds(90)
    while (-not (& $script)) {
        if ((Get-Date) -gt $until) { Shot 'late'; throw "$what did not come" }
        Start-Sleep -Milliseconds 250
    }
}
# Presses each button once it is there. The programs run from a copy with a name of their own, so any that begins so.
function Press($program, $buttons) {
    foreach ($button in $buttons) {
        Start-Sleep 1
        Shot "$program-$button"
        Wait-For "the button $button" { [Terminals]::Press($program, @($button)) }
    }
}
$bad = @()
function Look-Back($what, $expected) {
    $terminals = @(Get-Terminals)
    $windows = @(Get-Windows)
    foreach ($w in $windows) { Write-Host "$what, a window: $($w.About)" }
    $script:bad += $terminals | ForEach-Object { "$what, a terminal: $_" }
    $script:bad += $windows | Where-Object { -not (& $expected $_) } | ForEach-Object { "$what, a window: $($_.About)" }
}
$browser = { param($w) $w.Program -in 'msedge.exe', 'chrome.exe' -and $w.Title -eq $identity.name }

$name = [IO.Path]::GetFileNameWithoutExtension($Setup)
Start-Process $Setup
Press $name 'Next', 'Install', 'Finish'
Wait-For 'its window' { Get-CimInstance Win32_Process -Filter "Name='msedge.exe'" | Where-Object { $_.CommandLine -like '*--app=*open.html*' } }
Start-Sleep 10
Shot 'opened'
Look-Back 'the setup' { param($w) $w.Program -like "$name*" -or (& $browser $w) }

Get-Process msedge, $identity.window, $identity.program -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep 2
[Terminals]::TakeWindows() | Out-Null
Start-Process "$Dir\unins000.exe"
Press '_' 'Yes', 'OK'
Wait-For 'the end of the removal' { -not (Test-Path "$Dir\$($identity.window).exe") }
Look-Back 'the removal' { param($w) $w.Program -like 'unins*' -or $w.Program -like '_*' }
if ($bad) { throw ($bad -join "`n") }
'Nothing else showed.'
