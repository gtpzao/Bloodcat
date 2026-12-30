# BloodDesk companion integration (development)

Upstream: [BloodDesk 3.4.2](https://github.com/Dafenxz0/blooddesk/tree/v3.4.2), pinned to commit `70a46eb6b8e47b1c393f98cc563d6657af841bbf`, MIT license (included). Build it separately with Blood 0.0.26 and the upstream locked first-party packages; Bloodcat remains on Blood 0.0.25. No upstream installer, updater, SYSTEM service or public relay runs as part of the integration.

The upstream native GUI starts its host and public internet tunnel on launch. Do not invoke that GUI automatically from Bloodcat. The companion patch adds `host --yolo-local`: numeric loopback TCP binding, no separate UDP endpoint in the TCP-tunnel companion build, no permanent password, no public address/relay, fresh identity, and no authenticated session takeover. The viewer consumes its PIN from its private child environment. Normal upstream source remains preserved separately.

The optional **YOLO In · Gerar + Tela** control explicitly asks the host to grant visual control before starting the companion. The existing YOLO In Generate/Join workflow still works without it. A visual grant is carried in the same temporary authenticated invitation; the client opens a numeric loopback-only SSH forwarding channel and the native viewer, tied to the same Windows job lifetime. No network listener or viewer is launched simply by opening Bloodcat. Stop/close revokes the session and terminates its companion children. The invite remains sensitive, expires for new SSH authentication, and an already authenticated session continues until ended.

Build the pinned companion with `integrations/blooddesk/build-companion.ps1 -SourceCheckout <pinned checkout> -BloodBin <verified Blood 0.0.26> -OutputPath <new output exe>` in an SDK-enabled shell. Use the resulting local companion build and hash with `desktop/build.ps1 -BloodDeskPath <audited exe> -BloodDeskSha256 <verified hash>`. A normal build without those options does not enable the visual companion. Build it from the exact upstream source and `yolo-local.patch`; do not substitute an unreviewed executable. Preserve the MIT notice. No binary is committed to Git.

Feature goals include screen, mouse, keyboard, and native BloodDesk session features within the explicitly authorized operating-system privileges. Direct WAN/UDP acceleration, unattended services, auto-updates, secure desktop/UAC control and automatic network exposure are not enabled by the YOLO integration. Direct media over TCP, audio, clipboard and files require separate end-to-end validation; do not advertise all of them as verified merely because the upstream project supports them.

Validation gates: source check and native tests; malformed/expired invite and hash mismatch rejection; loopback binding and child-process revocation; offline GUI controls; isolated synthetic connection; finally a real two-device authorized visual session. Until the final gate, this integration is an experimental preview only; do not present it as a validated stable release.
## Development validation recorded

- Full upstream BloodDesk: 50/50 native tests passed. Guarded companion profile: 52/52 passed and compiled locally with Blood 0.0.26.
- Bloodcat: 215/215 native tests and host invitation/hash/job cleanup tests passed. Windows offline GUI confirmed the Generate + Screen button and rejected malformed invitations without starting the companion.
- Native CLI and server forwarded synthetic data through an authenticated loopback SSH mapping in an isolated Linux namespace; the established mapping stayed active after invitation expiry. Reproduce with tests/test-forward-linux.sh and the frozen reference.
- No live desktop capture, keyboard/mouse control, actual device-to-device visual session, or performance claim has been validated.
