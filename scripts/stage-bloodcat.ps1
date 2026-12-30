param([Parameter(Mandatory=$true)][string]$Destination)
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
$files=Get-ChildItem "$root\src\bloodcat" -Recurse -File -Filter '*.blood'
$dups=@($files|Group-Object Name|Where-Object Count -gt 1)
if($dups.Count){throw "Duplicate Blood source filename: $($dups.Name -join ', ')"}
if(!($files|Where-Object Name -eq 'package.blood')){throw 'Missing package manifest'}
New-Item -ItemType Directory -Force $Destination|Out-Null
foreach($f in $files){Copy-Item -LiteralPath $f.FullName -Destination (Join-Path $Destination $f.Name) -Force}
Write-Output "Staged $($files.Count) Blood source files."