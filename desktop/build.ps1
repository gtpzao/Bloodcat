param([string]$OutputDirectory=".\dist\windows-x64",[string]$BloodDeskPath="",[string]$BloodDeskSha256="")
$ErrorActionPreference='Stop'
$desktop=$PSScriptRoot
$out=[IO.Path]::GetFullPath($OutputDirectory)
$blood=if($env:BLOOD_BIN){$env:BLOOD_BIN}else{"blood"}
$go=if($env:GO_BIN){$env:GO_BIN}else{"go"}
$hostFlags='-s -w'
if($BloodDeskPath){
 if($BloodDeskSha256 -notmatch '^[0-9a-fA-F]{64}$'){throw 'Provide the verified SHA-256 of the audited BloodDesk companion.'}
 $BloodDeskPath=(Resolve-Path -LiteralPath $BloodDeskPath).Path
 $actual=(Get-FileHash -LiteralPath $BloodDeskPath -Algorithm SHA256).Hash.ToLowerInvariant()
 if($actual -ne $BloodDeskSha256.ToLowerInvariant()){throw 'BloodDesk companion hash mismatch.'}
 $hostFlags += " -X main.bloodDeskSHA256=$actual"
}
if(!$env:BLOOD_STD_DIR -or !(Test-Path -LiteralPath "$env:BLOOD_STD_DIR\package.blood")){throw "Set BLOOD_STD_DIR to the matching std package."}
if(!$env:BLOOD_MINGW_BIN){throw "Set BLOOD_MINGW_BIN to LLVM MinGW bin."}
$ming=$env:BLOOD_MINGW_BIN
$w=Join-Path ([IO.Path]::GetTempPath()) ("bloodcat-gui-"+[guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force $out,"$w\std","$w\bloodcat_gui"|Out-Null
Copy-Item "$env:BLOOD_STD_DIR\*" "$w\std" -Recurse -Force
Copy-Item "$desktop\bloodcat_gui\*.blood" "$w\bloodcat_gui" -Force
[IO.File]::WriteAllText("$w\workspace.blood",'Workspace { members: ["std","bloodcat_gui"] }')
$env:CC="$ming\x86_64-w64-mingw32-clang.exe";$env:CGO_ENABLED='1';$env:GOTOOLCHAIN='local'
Push-Location "$desktop\host"
try{& $go build -mod=readonly -trimpath -buildmode=c-shared -ldflags $hostFlags -o "$out\bloodcat-gui-host.dll" .;if($LASTEXITCODE){throw 'GUI host compile failed'}}finally{Pop-Location}
[IO.File]::WriteAllText("$w\bloodcat_gui\host.def","LIBRARY bloodcat-gui-host.dll`nEXPORTS`n bc_gui_process`n")
& "$ming\llvm-dlltool.exe" -m i386:x86-64 -d "$w\bloodcat_gui\host.def" -l "$w\bloodcat_gui\bloodcat-gui-host.lib";if($LASTEXITCODE){throw 'GUI import library failed'}
$env:LIB="$w\bloodcat_gui;$env:LIB"
Push-Location $w
try{& $blood --db "$w\cache" build bloodcat_gui.main --release -o "$out\Bloodcat-GUI.exe";if($LASTEXITCODE){throw 'GUI compile failed'}}finally{Pop-Location}
Copy-Item "$desktop\..\assets\Bloodcat.ico" "$out\Bloodcat.ico" -Force; python "$desktop\embed-icon.py" "$out\Bloodcat-GUI.exe" "$out\Bloodcat.ico";if($LASTEXITCODE){throw 'Icon embedding failed'}
Copy-Item "$desktop\README.md" "$out\LEIA-ME.md" -Force
if($BloodDeskPath){Copy-Item -LiteralPath $BloodDeskPath -Destination "$out\blooddesk-yolo.exe" -Force; Copy-Item -LiteralPath "$desktop\..\integrations\blooddesk\LICENSE" -Destination "$out\BLOODDESK-LICENSE.txt" -Force}
Write-Output "GUI compiled in $out."