param([string]$OutputDirectory=".\dist\windows-x64")
$ErrorActionPreference='Stop'
$desktop=$PSScriptRoot
$out=[IO.Path]::GetFullPath($OutputDirectory)
$blood=if($env:BLOOD_BIN){$env:BLOOD_BIN}else{"blood"}
$go=if($env:GO_BIN){$env:GO_BIN}else{"go"}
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
try{& $go build -mod=readonly -trimpath -buildmode=c-shared -ldflags '-s -w' -o "$out\bloodcat-gui-host.dll" .;if($LASTEXITCODE){throw 'GUI host compile failed'}}finally{Pop-Location}
[IO.File]::WriteAllText("$w\bloodcat_gui\host.def","LIBRARY bloodcat-gui-host.dll`nEXPORTS`n bc_gui_process`n")
& "$ming\llvm-dlltool.exe" -m i386:x86-64 -d "$w\bloodcat_gui\host.def" -l "$w\bloodcat_gui\bloodcat-gui-host.lib";if($LASTEXITCODE){throw 'GUI import library failed'}
$env:LIB="$w\bloodcat_gui;$env:LIB"
Push-Location $w
try{& $blood --db "$w\cache" build bloodcat_gui.main --release -o "$out\Bloodcat-GUI.exe";if($LASTEXITCODE){throw 'GUI compile failed'}}finally{Pop-Location}
Copy-Item "$desktop\..\assets\Bloodcat.ico" "$out\Bloodcat.ico" -Force; python "$desktop\embed-icon.py" "$out\Bloodcat-GUI.exe" "$out\Bloodcat.ico";if($LASTEXITCODE){throw 'Icon embedding failed'}
Copy-Item "$desktop\README.md" "$out\LEIA-ME.md" -Force
Write-Output "GUI compiled in $out."