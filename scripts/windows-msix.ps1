# Build an unsigned package for Partner Center, not for direct installation.
param(
    [Parameter(Mandatory)][version]$Version,
    [Parameter(Mandatory)][string]$ExePath,
    [string]$OutPath = "dist/clipsync.msix"
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
Set-Location "$PSScriptRoot/.."

# Store versions must start above zero and leave the revision for Microsoft.
# Offset every major so 1.0.0 still upgrades 0.x packages.
$packageVersion = [version]::new($Version.Major + 1, $Version.Minor, $Version.Build, 0)
$stage = "desktop/build/msix"
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory "$stage/Assets" | Out-Null
Copy-Item $ExePath "$stage/clipsync.exe"
Copy-Item LICENSE, THIRD_PARTY_LICENSES.md $stage
Copy-Item "assets/windows/msix/*.png" "$stage/Assets"

$manifest = Get-Content -Raw assets/windows/msix/AppxManifest.xml
$manifest.Replace("@VERSION@", $packageVersion.ToString()) | Set-Content -Encoding utf8NoBOM "$stage/AppxManifest.xml"

$outDir = Split-Path -Parent $OutPath
if ($outDir -and !(Test-Path $outDir)) { New-Item -ItemType Directory -Force $outDir | Out-Null }

$sdk = "${env:ProgramFiles(x86)}/Windows Kits/10/bin"
$makeappx = Get-Item "$sdk/10.*/x64/makeappx.exe" |
    Sort-Object { [version]$_.Directory.Parent.Name } -Descending | Select-Object -First 1
if (!$makeappx) { throw "Install the Windows SDK to build clipsync.msix" }
& $makeappx.FullName pack /o /d $stage /p $OutPath
