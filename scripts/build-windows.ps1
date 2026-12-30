param([ValidateSet("isolated","release")][string]$Profile="isolated",[string]$OutputDirectory=".\dist\windows-x64",[switch]$Test)
$ErrorActionPreference="Stop"
$root=Split-Path -Parent $PSScriptRoot
$go=if($env:GO_BIN){$env:GO_BIN}else{"go"}
$blood=if($env:BLOOD_BIN){$env:BLOOD_BIN}else{"blood"}
if(!$env:BLOOD_STD_DIR -or !(Test-Path -LiteralPath "$env:BLOOD_STD_DIR\package.blood")){throw "Set BLOOD_STD_DIR to the matching Blood standard library."}
if(!$env:BLOOD_MINGW_BIN){throw "Set BLOOD_MINGW_BIN to the LLVM MinGW bin directory."}
$ming=$env:BLOOD_MINGW_BIN
$out=[IO.Path]::GetFullPath($OutputDirectory)
$w=Join-Path ([IO.Path]::GetTempPath()) ("bloodcat-build-"+[guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force $out,"$w\std","$w\bloodcat"|Out-Null
Copy-Item "$env:BLOOD_STD_DIR\*" "$w\std" -Recurse -Force
& "$PSScriptRoot\stage-bloodcat.ps1" -Destination "$w\bloodcat"
[IO.File]::WriteAllText("$w\workspace.blood",'Workspace { members: ["std","bloodcat"] }')
$env:CGO_ENABLED="1";$env:CC="$ming\x86_64-w64-mingw32-clang.exe";$env:GOTOOLCHAIN="local"
$ld="-s -w";if($Profile -eq "release"){$ld+=" -X main.bloodcatRuntimeProfile=release";$f="$w\bloodcat\runtime_profile.blood";$src=[IO.File]::ReadAllText($f).Replace("BLOODCAT_RELEASE_MODE:bool=false","BLOODCAT_RELEASE_MODE:bool=true");[IO.File]::WriteAllText($f,$src)}
Push-Location "$root\bridge\cbor"
try{& $go build -mod=readonly -trimpath -buildmode=c-shared -ldflags $ld -o "$out\bloodcat-cbor.dll" .;if($LASTEXITCODE){throw "Bridge build failed"}}finally{Pop-Location}
& "$ming\llvm-dlltool.exe" -m i386:x86-64 -d "$root\include\bloodcat-cbor.def" -l "$w\bloodcat\bloodcat-cbor.lib";if($LASTEXITCODE){throw "Import library failed"}
$env:LIB="$w\bloodcat;$env:LIB";$env:PATH="$out;$env:PATH"
Push-Location $w
try{& $blood --db "$w\cache" build bloodcat.main --release -o "$out\bloodcat.exe";if($LASTEXITCODE){throw "Bloodcat build failed"}}finally{Pop-Location}
if($Test){
 if($Profile -ne "isolated"){throw "Native tests require isolated profile."}
 Copy-Item "$out\bloodcat-cbor.dll" "$w\bloodcat" -Force; Copy-Item "$out\bloodcat-cbor.dll" "$w" -Force
 Push-Location "$root\bridge\cbor"
 try{& $go build -mod=readonly -trimpath -o "$w\stun-fixture.exe" ./testfixture/stun;if($LASTEXITCODE){throw "STUN fixture build failed"}}finally{Pop-Location}
 $env:BLOOD_TEST_COHORT="0";$env:BLOOD_NO_VERDICT_CACHE="1";$env:Path="$w;$w\bloodcat;$env:Path"
 Push-Location $w
 try{python "$root\scripts\native-test-fixture.py" "$w\stun-fixture.exe" $blood --db "$w\cache" test bloodcat --engine native;if($LASTEXITCODE){throw "Native tests failed"}}finally{Pop-Location}
}
Copy-Item "$root\assets\Bloodcat.ico" "$out\Bloodcat.ico" -Force; python "$root\desktop\embed-icon.py" "$out\bloodcat.exe" "$out\Bloodcat.ico";if($LASTEXITCODE){throw "CLI icon embedding failed"}; Copy-Item "$root\LICENSE" $out -Force
Write-Output "Built $Profile Bloodcat in $out (scratch workspace: $w)."