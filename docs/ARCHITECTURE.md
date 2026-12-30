# Architecture and original compatibility

Blood sources in src/bloodcat implement command dispatch, policy, wire objects, connection scheduling, authorization, service behavior, CLI and SDK contracts. bridge/cbor contains pinned Go dependencies and platform/network adapters; bridge/cbor/enginecore contains the shared engine adapter. The Windows UI is under desktop, native C ABI under native-abi and include; Apple host helpers under apple; web and webcore implement the browser host and Blood WASM policy.

Domain subfolders organize the single Bloodcat package. The build scripts stage uniquely named files into a flat scratch package for Blood 0.0.25, preserving namespace and compiler behavior. Core application, CLI, API, networking, service, protocol, platform and test-support files are separated. The reference is Tailcat 0.8.0, commit b9491c13c63925af4119aca70bd21b1691ff3d5b. Keep the upstream WireGuard/magicsock/DERP/gVisor primitives and wire formats. tc_* symbols, Tailcat-Mode HTTP header, TailcatKit compatibility manifest, upstream Go module references and address formats intentionally keep their original names. They are interoperability contracts, not user-facing branding.

Development mode restricts network destinations to loopback and isolated fixture scopes; release mode is enabled only by the explicit build profile. Neither startup nor opening the GUI starts connections automatically.
Brand artwork is canonical in assets/bloodcat.png; scripts/generate-brand.ps1 produces icon sizes and preview PNGs. The desktop build embeds the ICO in the PE resources. Web and README use the approved transparent artwork and red/black palette.

