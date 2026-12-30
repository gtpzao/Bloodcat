# Validation scope (0.0.1)

- 118/118 original code/test/tool units mapped and validated in the available environment (26,203 source inventory lines); 3,283 additional original lines are documentation, configuration, workflows and licenses, not additional source units.
- 214 native Blood tests passed; core differential comparisons against the frozen Tailcat 0.8.0 reference produced no divergences in the exercised cases.
- Linux isolated namespaces: reciprocal TCP/UDP, direct/relay, SSH/SFTP, browser, performance, native Kit and original-client interop. Chromium original browser UI: four scenarios passed.
- Windows x64: native executable, C ABI, loopback SSH/SCP/ConPTY, native GUI version/controls and browser asset smoke verified.
- Apple: four compiler wrapper argument contracts verified with synthetic SDK/runner; SwiftPM host manifest equivalent and native Kit behavior tested. Actual macOS/iOS SDK and hardware builds are not certified.
- External device-to-device connection and long-running public deployments have not been tested. This is not a security certification.

The source/bridge development profile intentionally restricts networking. Public CI exercises bridge tests and builds; full Blood native tests require a separately installed compiler and standard library. CI status does not imply external peer or Apple certification.