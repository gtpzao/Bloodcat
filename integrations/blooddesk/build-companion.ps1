# Build the pinned BloodDesk companion; never execute the host/viewer.
param(
 [Parameter(Mandatory=$true)][string]$SourceCheckout,
 [Parameter(Mandatory=$true)][string]$BloodBin,
 [Parameter(Mandatory=$true)][string]$OutputPath
)
$ErrorActionPreference='Stop'
$manifest=Get-Content -LiteralPath (Join-Path $PSScriptRoot 'upstream.json') -Raw | ConvertFrom-Json
$source=(Resolve-Path -LiteralPath $SourceCheckout).Path
$compiler=(Resolve-Path -LiteralPath $BloodBin).Path
$version=(& $compiler --version) -join ' '
if($LASTEXITCODE -ne 0 -or !$version.StartsWith('blood 0.0.26')){throw 'Use verified Blood 0.0.26.'}
$resolved=git -C $source rev-parse HEAD
if($LASTEXITCODE -ne 0 -or $resolved -ne $manifest.commit){throw 'Source checkout does not match pinned BloodDesk commit.'}
$out=[IO.Path]::GetFullPath($OutputPath)
if(Test-Path -LiteralPath $out){throw 'Output already exists; choose a new output path.'}
New-Item -ItemType Directory -Force (Split-Path -Parent $out)|Out-Null
$work=Join-Path ([IO.Path]::GetTempPath()) ('blooddesk-yolo-src-'+[Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $work|Out-Null
$archive=Join-Path $work 'pinned-source.zip'
git -C $source archive --format=zip --output=$archive $manifest.commit
if($LASTEXITCODE -ne 0){throw 'Could not export pinned source'}
$checkout=Join-Path $work 'src'
Expand-Archive -LiteralPath $archive -DestinationPath $checkout
Push-Location $checkout
try{
 git apply --unidiff-zero --check (Join-Path $PSScriptRoot 'yolo-local.patch')
 if($LASTEXITCODE -ne 0){throw 'Patch no longer applies'}
 git apply --unidiff-zero (Join-Path $PSScriptRoot 'yolo-local.patch')
 if($LASTEXITCODE -ne 0){throw 'Patch failed'}
 $lock=(Get-FileHash -LiteralPath 'package.lock').Hash
 & $compiler pkg fetch
 if($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath 'package.lock').Hash -ne $lock){throw 'Pinned dependency fetch failed or lock changed'}
 & $compiler check --frozen --all-errors
 if($LASTEXITCODE -ne 0){throw 'Source check failed'}
 & $compiler test --frozen --engine native
 if($LASTEXITCODE -ne 0){throw 'Companion native tests failed'}
 & $compiler build --frozen --release --opt z --lto full -o $out
 if($LASTEXITCODE -ne 0){throw 'Companion compile failed'}
} finally {Pop-Location}
$hash=(Get-FileHash -LiteralPath $out -Algorithm SHA256).Hash.ToLowerInvariant()
Write-Output "Verified companion: $out"
Write-Output "SHA256: $hash"
Write-Output "Use the hash with desktop/build.ps1 -BloodDeskPath <path> -BloodDeskSha256 <sha256>."