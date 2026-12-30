# Publication baseline

Bloodcat starts future development from the consolidated `main` branch. The original port history and release tags are preserved; the baseline is a new checkpoint, not a history rewrite.

- Historical baseline release: [v0.0.3](https://github.com/gtpzao/Bloodcat/releases/tag/v0.0.3), an experimental Windows pre-release with YOLO In and the security remediation. Its tag identifies the exact source of the downloadable archive.
- The baseline includes the subsequent dependency maintenance changes to Actions setup-go and the Go compression dependency. These post-release source changes do not alter or replace the v0.0.3 archive.
- Original source compatibility, explicit authorization, and upstream license/attribution remain part of the project policy. See [validation scope](VALIDATION.md), [security policy](../SECURITY.md), and [release process](../RELEASING.md).

Release verification covered 214 native Blood tests, six CI jobs, and the uploaded archive checksum. This is not a production or independent security certification; platform and external-device limitations are documented in the release notes.