<p align="center">
  <img src="assets/brand-header.svg" alt="Bloodcat — encrypted peer connectivity in Blood" width="100%">
</p>

# Bloodcat 🩸

**BLACK CAT. RED EYES. ENCRYPTED CONNECTIONS.**

<p align="center"><img alt="Bloodcat mark" src="assets/bloodcat-128.png" width="84"></p>

Encrypted peer-to-peer connectivity, reimplemented in **Blood**.

Bloodcat is an independent BSD-3-Clause port of [Tailscale Tailcat v0.8.0](https://github.com/tailscale/tailcat/tree/v0.8.0). Blood owns the application protocol, policy, CLI, native Kit and desktop orchestration; pinned Go dependencies provide the cryptographic and networking primitives, platform services and C ABI bridge. It is not an official Tailscale product.

![Measured language breakdown](docs/assets/source-languages.svg)

> GitHub Linguist does not yet register Blood, so its sidebar omits .blood source files. This independently generated breakdown counts tracked source bytes, including tests and platform adapters. See [source statistics](docs/source-stats.json) and [Linguist documentation](https://github.com/github-linguist/linguist/blob/main/docs/overrides.md#detectable).

## Repository layout

| Directory | Responsibility |
| --- | --- |
| src/bloodcat | Blood application, protocol, CLI, API, services and test support |
| bridge/cbor | Pinned Go network, cryptography and platform adapters |
| desktop | Native Blood Win32 desktop application and its host adapter |
| web / webcore | Browser frontend, WebAssembly core and build tooling |
| native-abi / include | C-compatible SDK and public headers |
| apple | Apple SDK/toolchain compatibility wrappers |
| scripts | Reproducible staging, builds, tests and source reporting |
| docs | Architecture, build and validation information |

## Download and run

Download the Windows x64 portable archive from [Releases](https://github.com/gtpzao/Bloodcat/releases), extract the whole directory, and open **Bloodcat-GUI.exe**. No installer, automatic startup or firewall modification is required by the package. Keep the DLLs and web assets beside the executable.

No connection starts automatically. Only share a pairing address with an intended, authorized peer. The address can contain secret key material.

## YOLO In (experimental Windows pairing)

Generate and join a consent-based authenticated session using one temporary invitation. It offers the remote terminal and host SSH capabilities under the host account: no automatic elevation, background startup, or arbitrary port exposure. All original commands remain available through their explicit controls. See [YOLO In](docs/YOLO-IN.md) for the exact capability matrix and validation status. The 0.0.4 preview package also includes the optional, consent-based [BloodDesk companion](integrations/blooddesk/README.md).

## CLI quick start

In a terminal in the extracted directory:

| Command | Purpose |
| --- | --- |
| `bloodcat version` | Show version |
| `bloodcat help` | Show available commands |
| `bloodcat serve 8080` | Share an explicitly selected local service |
| `bloodcat ping <address>` | Check an authorized peer |
| `bloodcat recv ./inbox` | Receive files into a selected folder |
| `bloodcat cp report.pdf <address>:` | Send the named file to a receiver |
| `bloodcat ls <address>` | List permitted remote files |
| `bloodcat ssh <address>` | Connect to a properly authorized SSH service |
| `bloodcat forward <address> 18080:8080` | Map a remote service to local loopback |
| `bloodcat browse <address>` | Open an authorized web service |
| `bloodcat perf <address>` | Measure permitted connection performance |
| `bloodcat genkey --key=my-key` | Generate a persistent identity |
| `bloodcat parse <address>` | Inspect an address locally |

Use `bloodcat help <command>` for arguments. On Windows invoke `.loodcat.exe` from PowerShell. The graphical application presents the same commands without shell interpolation. For advanced flags, use the CLI.

## Build, contribute and verify

- [Installation and reproducible builds](INSTALL.md)
- [Architecture and compatibility](docs/ARCHITECTURE.md)
- [Validation and platform status](docs/VALIDATION.md)
- [Contributor guidelines](CONTRIBUTING.md) and [agent guidance](AGENTS.md)
- [LLM-friendly command reference](llms.txt): complete public command catalog and links for agents
- [Security policy](SECURITY.md)
- [Release process](RELEASING.md)
- [Publication baseline](docs/BASELINE.md)
- [Changelog](CHANGELOG.md)

### Release status

The **0.0.4 experimental preview** adds an optional BloodDesk visual companion. The previous v0.0.3 release remains available. Screen, input, audio and clipboard have not been validated between physical Windows devices. Windows x64 desktop, CLI and web assets have been built and verified locally. Native Linux interoperability and browser tests passed in isolated networks; physical Apple devices/SDK and external peer-to-peer operation have not yet been certified. See validation details before use outside a test environment.

## License and attribution

BSD 3-Clause. Original copyright © Tailscale Inc and contributors; see [LICENSE](LICENSE). Protocol identifiers, C ABI names, pinned dependencies and upstream references retain their names intentionally for compatibility. Third-party license notices accompany binary distributions.