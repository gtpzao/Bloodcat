# Release process

1. Use a clean checkout; confirm pinned dependencies and the version constants in cli_help.blood.
2. Run native Blood tests with isolated profile, pinned Go bridge tests, relevant interoperability and desktop/browser smoke tests. Record verified platforms and limitations.
3. Build release mode separately; supply the executables, matching native libraries, browser assets, LICENSE and dependency notices. Generate dependency notices with `python scripts/dependency-notices.py --distribution <dir>` from the matching Go/CGO build environment. Run scripts/package-windows.ps1 -Distribution <dir> -Version <version> -Destination <dir>. It checks version, embedded icons, required files, every archive member hash, and writes SHA256SUMS.txt.
4. Review the tracked contents for secrets or local paths. Prepare the changelog, release notes and artifact checksums.
5. Only after maintainer authorization, tag the verified commit and create the GitHub release with platform-labelled assets. No automatic publishing workflow runs on pull requests.

Example: gh release create v0.0.1 path/to/verified.zip --title "Bloodcat 0.0.1" --notes-file RELEASE_NOTES.md

For the 0.0.4 visual preview, include the audited pinned BloodDesk companion and MIT notice, and label the release experimental. Do not describe visual interoperability, Apple builds or external networking as validated until tested.