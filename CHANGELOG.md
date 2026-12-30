# Changelog

## 0.0.4 — Experimental BloodDesk preview

- Optional consent-based visual invitation and authenticated local companion; the original terminal-only operation remains available.
- BloodDesk 3.4.2 pinned, MIT notice included. No persistent host service or automatic public tunnel.
- 215 Bloodcat native tests, 52 companion native tests and an isolated authenticated forwarding test passed. Live visual interoperability is not yet validated.

## 0.0.3 — YOLO In and security hardening

- Update the pinned Go toolchain and networking/SFTP dependencies in response to known vulnerability advisories; prune unused legacy browser-test dependency pins.
- Avoid copying an SFTP request containing a synchronization lock; preserve the original request when notifying the rooted file policy.
- Add the focused regression and static bridge checks to CI.
- Experimental YOLO In Generate/Join controls for consent-based Windows SSH pairing; invitations expire for new connections but an established connection remains active until stopped.
- Original explicit controls remain available; remote screen control and actual two-device Windows certification are not included.

## 0.0.2 — Visual identity and repository organization

- Approved transparent red-eyed cat artwork in Windows executable resources, shortcut icon, README banner and browser favicon; red-black native and browser presentation.
- Source reorganized by domain with reproducible staging and measured language composition.
- Pinned native Linux and bridge CI jobs; local Windows GUI and web smoke checks.
- Windows x64 portable release rebuilt from this version. Apple SDK/hardware and external two-device testing remain outstanding.


## 0.0.1 — Initial Bloodcat port

- Blood-native application logic and command-line interface; pinned Go bridge for networking, crypto and platform services.
- Windows x64 portable desktop GUI and CLI, browser distribution, native Kit and compatibility ABI.
- Original protocol compatibility tested on isolated local transport; direct/relay, TCP/UDP, SSH/SFTP, web and performance test paths exercised.
- 118/118 original code/test/tool inventory units mapped and verified within the available environment; 214 native Blood tests passed.
- Apple SDK/hardware and two-device external connection testing remain outstanding.

For historical upstream changes, see the original Tailcat repository and its changelog. The Bloodcat changelog starts here.