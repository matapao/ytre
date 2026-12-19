# Signs a package with a certificate made for this run and trusted on this computer alone: for tests. The Store
# signs what it distributes. The certificate's subject has to be the package's publisher.
param(
    [Parameter(Mandatory)][string]$Package,
    [Parameter(Mandatory)][string]$Distribution
)
$ErrorActionPreference = 'Stop'
$publisher = (Get-Content -Raw "$Distribution\identity.json" | ConvertFrom-Json).publisher
$bin = "${env:ProgramFiles(x86)}\Windows Kits\10\bin"
$native = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
$signtool = $native, 'x64' | ForEach-Object { Get-ChildItem "$bin\10.*\$_\signtool.exe" -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1 } | Select-Object -First 1
if (-not $signtool) { throw 'no signtool.exe in the Windows SDK' }
$cert = Get-ChildItem Cert:\CurrentUser\My | Where-Object Subject -EQ $publisher | Select-Object -First 1
if (-not $cert) {
    $cert = New-SelfSignedCertificate -Type Custom -Subject $publisher -KeyUsage DigitalSignature `
        -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(2) `
        -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
    $store = New-Object Security.Cryptography.X509Certificates.X509Store 'TrustedPeople', 'LocalMachine'
    $store.Open('ReadWrite')
    $store.Add((New-Object Security.Cryptography.X509Certificates.X509Certificate2 (, $cert.Export('Cert'))))
    $store.Close()
}
& $signtool.FullName sign /fd SHA256 /sha1 $cert.Thumbprint $Package
if ($LASTEXITCODE) { throw "signtool: $LASTEXITCODE" }
