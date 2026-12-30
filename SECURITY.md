# Security

The 0.0.2 pre-release contains dependency versions superseded by the subsequent security-hardening work. Until a new verified build is available, treat 0.0.2 as an experimental historical artifact; do not use it for sensitive workloads.

Bloodcat is an initial experimental port, not a certified remote-access security product. Use only devices and services you own or have permission to access. Pairing addresses may contain secret material; treat them as credentials. Use explicit allowlists and SSH authorization, expose only required services, and avoid no-auth SSH on untrusted networks. Keep private keys out of logs and reports.

Report vulnerabilities privately through the repository's Security > Report a vulnerability feature (if enabled). If unavailable, request a private reporting channel without posting sensitive reproduction data. For vulnerabilities in original Tailscale components, follow [upstream reporting](https://tailscale.com/.well-known/security.txt). No affiliation or endorsement is implied.

Automated tests must remain isolated. External peer operation and Apple platforms require further validation. Do not use the initial release for sensitive production workloads without an independent security review.