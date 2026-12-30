# Installing and building Bloodcat

## Windows x64 portable

1. Extract the entire release archive. It contains the Blood CLI and Win32 GUI, two native DLLs and the browser assets.
2. Open Bloodcat-GUI.exe, or run bloodcat.exe help in PowerShell.
3. Start an operation explicitly. Do not expose services you do not intend to share.

## Build prerequisites

- **[Blood 0.0.25](https://github.com/anomalyco/blood/releases/tag/v0.0.25)** compiler and matching std package. Download the platform release and verify its checksum from the official release page; obtain the matching std source from [the v0.0.25 tag](https://github.com/anomalyco/blood/tree/v0.0.25/std). The compiler and std are not vendored. Blood 0.x is pre-alpha; do not substitute a different compiler version without retesting.
- **Go 1.27.4** with CGO support; module dependencies are locked in bridge/cbor/go.mod and go.sum.
- Windows: LLVM/clang, LLVM MinGW (x86_64-w64-mingw32-clang and llvm-dlltool), Windows SDK/Visual Studio Build Tools for the Blood linker; Python 3 for the icon.
- Linux: clang and a compatible C linker. Browser build: LLVM wasm-ld, Go's wasm_exec.js, Node/Chromium for optional validation.

Use a clean shell. Set BLOOD_BIN, BLOOD_STD_DIR, GO_BIN (optional, default go), BLOOD_MINGW_BIN on Windows, and LIB with SDK/VC library directories. No machine-specific paths are embedded in the scripts.

### Windows

```powershell
$env:BLOOD_BIN = 'C:\path\to\blood.exe'
$env:BLOOD_STD_DIR = 'C:\path\to\std'
$env:BLOOD_MINGW_BIN = 'C:\path\to\llvm-mingw\bin'
# Run from an SDK-enabled shell (or set LIB to the appropriate SDK/VC directories).
.\scripts\build-windows.ps1 -Profile release -OutputDirectory .\dist\windows-x64
.\desktop\build.ps1 -OutputDirectory .\dist\windows-x64
```

The default development profile is isolated. A release profile is built in a separate temporary workspace with both native and Go bridge release modes selected; it does not modify the checkout. A user must explicitly run the released executable to start network operations.

### Linux (CLI)

```sh
export BLOOD_BIN=/path/to/blood
export BLOOD_STD_DIR=/path/to/std
sh scripts/build-linux.sh release ./dist/linux
./dist/linux/bloodcat version
```

The library remains next to the binary. Set LD_LIBRARY_PATH to the distribution directory if your dynamic linker requires it.

### Browser assets

```sh
export BLOODCAT_NATIVE=/absolute/path/to/bloodcat
sh web/build-dist.sh ./dist/web-dist
```

For the Windows package, place the resulting web-dist directory alongside the executables. The browser build uses the same pinned Go transport and native Blood WASM core. The browser communicates via WebSocket DERP; it does not use native direct UDP.

Apple host manifest/Kit source exists, but no Apple package is advertised as certified. See docs/VALIDATION.md.
Native isolated test suite on Windows: run .\scripts\build-windows.ps1 -Profile isolated -Test -OutputDirectory .\dist\test. It starts only synthetic localhost fixtures and uses the Blood native test engine.


Source is organized into src/bloodcat domain directories. Build scripts stage all uniquely named Blood units into a scratch package, so repository layout and the pinned compiler remain independent. Do not manually copy individual modules.
