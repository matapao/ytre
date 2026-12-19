# Packs a distribution as an MSIX with the Windows SDK: Distribution is its folder, Program the program for the
# command line, and Windowed the same one built with -H=windowsgui, which the Start menu, links and files open
# without a console window. With -Sign, it signs with a certificate made for this run and trusted on this computer
# alone: for tests. The Store signs what it distributes.
param(
    [Parameter(Mandatory)][string]$Distribution,
    [Parameter(Mandatory)][string]$Program,
    [Parameter(Mandatory)][string]$Windowed,
    [Parameter(Mandatory)][string]$Output,
    [Parameter(Mandatory)][ValidateSet('x64', 'arm64')][string]$Arch,
    [string]$Version = '0.0.1.0',
    [string]$Package = 'MSIXTest',
    [string]$Publisher = 'CN=MSIX test',
    [string]$PublisherName = 'MSIX test',
    [string]$Arguments = '',
    [switch]$Sign
)
$ErrorActionPreference = 'Stop'
$identity = Get-Content -Raw "$Distribution\identity.json" | ConvertFrom-Json

function Tool($name) {
    $bin = "${env:ProgramFiles(x86)}\Windows Kits\10\bin"
    $native = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
    foreach ($a in @($native, 'x64')) {
        $found = Get-ChildItem "$bin\10.*\$a\$name" -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1
        if ($found) { return $found.FullName }
    }
    throw "no $name in the Windows SDK"
}

$stage = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path "$stage\Assets" | Out-Null
try {
    Copy-Item $Program "$stage\$($identity.program).exe"
    Copy-Item $Windowed "$stage\$($identity.window).exe"
    Add-Type -AssemblyName System.Drawing
    $icon = [Drawing.Image]::FromFile((Resolve-Path "$Distribution\icon\icon-256.png"))
    foreach ($logo in @{ StoreLogo = 50; Square150x150Logo = 150; Square44x44Logo = 44 }.GetEnumerator()) {
        $image = New-Object Drawing.Bitmap $logo.Value, $logo.Value
        $canvas = [Drawing.Graphics]::FromImage($image)
        $canvas.InterpolationMode = 'HighQualityBicubic'
        $canvas.DrawImage($icon, 0, 0, $logo.Value, $logo.Value)
        $image.Save("$stage\Assets\$($logo.Key).png", [Drawing.Imaging.ImageFormat]::Png)
        $canvas.Dispose(); $image.Dispose()
    }
    $icon.Dispose()
    if ($Arguments) { $Arguments = " $Arguments" }
    $manifest = [IO.File]::ReadAllText("$PSScriptRoot\AppxManifest.xml")
    $values = @{ PACKAGE = $Package; NAME = $identity.name; PROGRAM = $identity.program; WINDOW = $identity.window; SCHEME = $identity.scheme; PUBLISHER = $Publisher; PUBLISHER_NAME = $PublisherName; VERSION = $Version; ARCH = $Arch; ARGS = $Arguments }
    foreach ($v in $values.GetEnumerator()) {
        $manifest = $manifest.Replace("@$($v.Key)@", [Security.SecurityElement]::Escape($v.Value))
    }
    [IO.File]::WriteAllText("$stage\AppxManifest.xml", $manifest)
    & (Tool 'makeappx.exe') pack /o /d $stage /p $Output
    if ($LASTEXITCODE) { throw "makeappx: $LASTEXITCODE" }
    if ($Sign) {
        $cert = Get-ChildItem Cert:\CurrentUser\My | Where-Object Subject -EQ $Publisher | Select-Object -First 1
        if (-not $cert) {
            $cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher -KeyUsage DigitalSignature `
                -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(2) `
                -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
            $store = New-Object Security.Cryptography.X509Certificates.X509Store 'TrustedPeople', 'LocalMachine'
            $store.Open('ReadWrite')
            $public = New-Object Security.Cryptography.X509Certificates.X509Certificate2 (, $cert.Export('Cert'))
            $store.Add($public)
            $store.Close()
        }
        & (Tool 'signtool.exe') sign /fd SHA256 /sha1 $cert.Thumbprint $Output
        if ($LASTEXITCODE) { throw "signtool: $LASTEXITCODE" }
    }
} finally {
    Remove-Item -Recurse -Force $stage
}
