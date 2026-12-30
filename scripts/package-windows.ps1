# Package a previously built and tested Windows distribution. No upload or tag creation.
param(
 [Parameter(Mandatory=$true)][string]$Distribution,
 [Parameter(Mandatory=$true)][string]$Version,
 [Parameter(Mandatory=$true)][string]$Destination
)
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
if($Version -notmatch '^\d+\.\d+\.\d+$'){throw 'Invalid version'}
$dist=(Resolve-Path -LiteralPath $Distribution).Path
$out=[IO.Path]::GetFullPath($Destination)
if($out.StartsWith($dist+'',[StringComparison]::OrdinalIgnoreCase)){throw 'Destination must not be inside distribution'}
New-Item -ItemType Directory -Force $out|Out-Null
$required=@('bloodcat.exe','Bloodcat-GUI.exe','bloodcat-cbor.dll','bloodcat-gui-host.dll','Bloodcat.ico','LICENSE','THIRD-PARTY-NOTICES.txt','LEIA-ME.md','web-dist/main.wasm','web-dist/main.wasm.gz','web-dist/main.wasm.zst','web-dist/core.wasm','web-dist/index.html','web-dist/app.js','web-dist/wasm_exec.js','web-dist/core_host.mjs','web-dist/browser_transport.mjs','web-dist/host_adapter.mjs')
if($Version -eq '0.0.4'){$required+=@('blooddesk-yolo.exe','BLOODDESK-LICENSE.txt','BLOODDESK-DEV.md')}
foreach($name in $required){if(!(Test-Path -LiteralPath (Join-Path $dist $name) -PathType Leaf)){throw "Missing package member: $name"}}
$versionText=(& "$dist\bloodcat.exe" version) -join ''
if($LASTEXITCODE -ne 0 -or !$versionText.StartsWith("bloodcat $Version ")){throw "Version mismatch: $versionText"}
python "$root\desktop\verify-icon.py" $dist
if($LASTEXITCODE){throw 'Icon resource validation failed'}
$files=@(Get-ChildItem -LiteralPath $dist -Recurse -Force -File | Where-Object Name -ne 'SHA256.json')
foreach($f in $files){if($f.Name -match '(^\.env(\.|$)|\.private\.json$|\.(pem|key|pfx|log|pyc)$)'){throw "Unexpected file in distribution: $($f.Name)"}}
$manifest=@($files | Sort-Object FullName | ForEach-Object{[pscustomobject]@{path=$_.FullName.Substring($dist.Length+1).Replace('\','/');sha256=(Get-FileHash -LiteralPath $_.FullName).Hash.ToLowerInvariant();bytes=$_.Length}})
[IO.File]::WriteAllText("$dist\SHA256.json",($manifest|ConvertTo-Json -Depth 4),[Text.UTF8Encoding]::new($false))
$archive=Join-Path $out "Bloodcat-Windows-x64-$Version.zip"
if(Test-Path -LiteralPath $archive){throw "Archive already exists: $archive"}
Add-Type -AssemblyName System.IO.Compression.FileSystem
[IO.Compression.ZipFile]::CreateFromDirectory($dist,$archive,[IO.Compression.CompressionLevel]::Optimal,$true)
$zip=[IO.Compression.ZipFile]::OpenRead($archive)
try{
 foreach($f in $manifest){
  $name=(Split-Path -Leaf $dist)+'/'+$f.path
  $member=@($zip.Entries|Where-Object {$_.FullName.Replace('\','/') -eq $name})
  if($member.Count -ne 1 -or $member[0].Length -ne $f.bytes){throw "Archive member mismatch: $name"}
  $stream=$member[0].Open()
  try{$digest=(Get-FileHash -InputStream $stream).Hash.ToLowerInvariant()}finally{$stream.Dispose()}
  if($digest -ne $f.sha256){throw "Archive hash mismatch: $name"}
 }
}finally{$zip.Dispose()}
$hash=(Get-FileHash -LiteralPath $archive).Hash.ToLowerInvariant()
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS.txt'),"$hash  $(Split-Path -Leaf $archive)`n",[Text.UTF8Encoding]::new($false))
"Verified $archive ($($manifest.Count) hashed files), SHA256 $hash"