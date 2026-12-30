# AGENTS.md — Bloodcat

## Scope and first steps

This file guides coding and operating agents working with Bloodcat. Read [llms.txt](llms.txt) for the public command catalog, then README.md, docs/ARCHITECTURE.md and docs/VALIDATION.md. Read docs/YOLO-IN.md and integrations/blooddesk/README.md before changing or using the experimental desktop pairing workflow. Follow more specific repository guidance when present. Work in this repository only unless the maintainer separately authorizes another scope.

The reference is Tailcat v0.8.0, commit b9491c13c63925af4119aca70bd21b1691ff3d5b. Bloodcat 0.0.4 is an experimental portable preview; do not assume a later version, production certification or full upstream BloodDesk parity. Consult the actual installed version and release notes.

## Using Bloodcat as an agent

1. First inspect `bloodcat version`, `bloodcat help` and `bloodcat help <command>`. On Windows use `./bloodcat.exe`. These are local discovery actions; do not launch network operations to discover what the tool supports.
2. For an authorized operation, establish the intended host, peer, service, directory, direction, privileges and desired endpoint before choosing the command. Use the narrowest suitable function and explicit authentication. A local app capability does not establish permission to use another computer.
3. Use a separate private/synthetic environment for automated testing. Never start a real host, public relay, remote session, capture, transfer, proxy or listener as an incidental background action. Keep any authorized session visible and revocable. Do not bypass UAC, authentication, consent, DNS protections or scope restrictions.
4. For file or service operations, choose only approved paths and ports, prefer read-only access when possible, avoid unintended recursive writes, and verify the result without exposing contents. For YOLO In, follow the documented host authorization and session lifecycle; never infer agent selection, automatic elevation or all-service access.
5. Treat invitations, pairing addresses, private keys, logs, screenshots and remote content as sensitive. Do not place them in prompts, telemetry or commits. Share only authorized public keys and redacted evidence. Do not persist credentials beyond the approved workflow.
6. Stop active processes/access when the requested operation is complete and report exactly what succeeded, what was not attempted and what remains unverified. A successful tunnel test is not proof of screen/input/audio interoperability.

## Project map

| Location | Responsibility |
| --- | --- |
| src/bloodcat | Native Blood app, protocol, policies, CLI, services, API, platform and test support |
| bridge/cbor | Pinned Go adapters, networking and cryptography; shared enginecore |
| desktop | Win32 Blood GUI, Go host and desktop build |
| web / webcore | Browser assets, transport, WebAssembly policy and build |
| native-abi / include | Public C-compatible contract |
| apple | Apple compatibility and SDK adapters |
| integrations/blooddesk | Pinned MIT visual companion, patch, build and isolated validation |
| scripts / .github/workflows | Controlled staging, builds, tests, source reporting and CI |
| docs | Architecture, test evidence, compatibility and operation boundaries |

## Development environment

- Blood **0.0.25** and its matching std package for Bloodcat, GUI and WASM core; Go **1.27.5**, pinned modules and CGO. BloodDesk uses its separately verified **0.0.26** compiler. Never substitute an unverified compiler, dependency or binary.
- Windows needs LLVM/clang, LLVM MinGW, Windows SDK/VC libraries and Python 3; Linux needs clang and appropriate linker; browser assets need wasm-ld and the pinned Go runtime. See INSTALL.md for exact preparation.
- Set BLOOD_BIN, BLOOD_STD_DIR, GO_BIN as needed and BLOOD_MINGW_BIN/LIB on Windows. Use configurable absolute paths. Builds stage the flat package into a scratch workspace; keep domain-organized source filenames globally unique.
- Default development builds use the isolated profile. Keep release mode separate; do not edit development constants to enable release networking.

## Commands and validation

From the repository root, after configuring matching dependencies:

```powershell
# Local Windows native tests with synthetic localhost fixtures
./scripts/build-windows.ps1 -Profile isolated -Test -OutputDirectory ./dist/test-win
```

```sh
# Linux CLI: isolated compiler/build smoke
sh scripts/build-linux.sh isolated ./dist/test-linux
# Source language report
python scripts/source-stats.py --check
```

For changes to the Go desktop host, run `go test -mod=readonly -count=1 -run '^TestYolo' -v .` and `go vet -mod=readonly ./...` in desktop/host. For Go bridge changes use the scoped tests and static checks specified in .github/workflows/test.yml. Use the pinned native test runner for changed Blood logic. Review INSTALL.md and scoped scripts for GUI, browser and the companion test instructions before invoking them.

Reproduce a bug first, run focused tests during implementation, then the relevant native, bridge and interop regressions. Use synthetic keys, loopback-only private fixtures and separate build outputs. Never contact public relays, start unattended access, or write outside a fixture during automated validation. Do not count an unexecuted test as a pass; record exact commands, results and limitations. For docs-only changes, verify links and examples against versioned help/source and run the relevant CI gate.

## Code and compatibility rules

- Prefer native Blood for application logic, policy and orchestration. Preserve established FFI ownership, error, deadline, cancellation and threading contracts. Keep Go adapters minimal and use pinned upstream libraries; do not reinvent cryptography.
- Preserve tc pairing formats, WireGuard/DERP identifiers, Tailcat-Mode, tc_* C ABI exports and upstream SDK compatibility names. These are protocol contracts, not branding targets.
- Keep authorization, private credential storage, bounded buffers and process lifecycle protections intact. Do not reintroduce automatic public exposure, silent capture, permanent remote services or privilege bypass. Retain host opt-in for the visual session.
- Keep one implementation per equivalent behavior. Use small focused changes and tests that check the relevant original semantics. Regenerate measured source statistics after source changes with `python scripts/source-stats.py`. Update user-facing docs and changelog with behavior changes.
- Never commit secrets, pairing addresses, user paths, runtime logs/cache, binaries or machine credentials; preserve original copyright, BSD license and MIT/third-party attribution.

## Pull requests and releases

Check branch/status first. Use a clear description of the problem, change, observed tests and known limitations. Review the diff and verify the relevant checks before merging. No history rewrites, publication, tags, pushes, releases or infrastructure changes without maintainer authorization. A documentation-only update must not alter an existing binary release tag or claim newly verified runtime behavior.

For an authorized release follow RELEASING.md. Verify the precise tested commit, package manifest and published checksum; retain previous release history and clearly label experimental features. Never represent Windows physical-device, Apple or visual tests as complete unless actually exercised. Keep the repository visibility unchanged unless specifically authorized.

## Keep the agent reference current

When public CLI help, supported flags, package versions, permission boundaries or features change, update llms.txt in the same change. Keep its public command table in sync with the actual executable and separate internal developer tools. Prefer links to canonical source and guides over duplicated implementation prose; include exact limitations. This file describes repository conventions, not a grant of authority over devices or user data.
