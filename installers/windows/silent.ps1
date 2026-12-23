# Installer checks run without a desktop. Always check Inno's exit status,
# including on upgrades where the previous files can still be present.
param(
    [Parameter(Mandatory)][string]$Program,
    [string]$Dir,
    [switch]$ExpectFailure
)

$arguments = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART')
if ($Dir) { $arguments += "/DIR=`"$Dir`"" }
$process = Start-Process -Wait -PassThru -FilePath $Program -ArgumentList $arguments
if (($process.ExitCode -ne 0) -ne $ExpectFailure.IsPresent) {
    throw "$Program exited with $($process.ExitCode)"
}
