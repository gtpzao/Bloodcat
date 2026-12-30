# Bloodcat agent guidance

- Work in this repository only. Read README, docs/ARCHITECTURE.md and docs/VALIDATION.md before changing behavior. The reference is Tailcat v0.8.0 commit b9491c13c63925af4119aca70bd21b1691ff3d5b.
- Prefer native Blood for application logic, policy and orchestration. Preserve established FFI ownership, error, deadline, cancellation and threading contracts. Go adapters should be minimal and use pinned upstream libraries; do not reinvent cryptography.
- Maintain protocol compatibility: tc pairing addresses, WireGuard/DERP identifiers, Tailcat-Mode header, tc_* C ABI exports and upstream SDK compatibility names are not rebranding targets.
- Keep isolated mode the default in source and build/test workspaces. Test with synthetic keys and loopback-only private network fixtures. Do not contact public relays, expose live services, activate unattended remote access or write outside a test fixture during automated validation.
- Reproduce bugs first; test the affected module, then run relevant native/bridge/interop regressions. Avoid repeating unrelated expensive tests unnecessarily. Record exact commands, evidence and limitations; never count an unexecuted test as a pass.
- Never commit secrets, private pairing addresses, user paths, runtime logs/cache, build binaries or local machine credentials. Retain upstream copyright, BSD license and third-party notices.
- Do not publish, tag, push, release or change public infrastructure without explicit maintainer authorization. Do not enable network functionality by default in development mode.
- Update docs and changelog with user-visible changes. Use portable configurable paths rather than workstation-specific paths.
- Source units are grouped by domain in src/bloodcat. Keep filenames globally unique; staging scripts flatten them for the pinned compiler. Regenerate the measured source chart after source changes with python scripts/source-stats.py.
