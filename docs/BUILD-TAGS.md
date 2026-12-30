# Build configuration

Blood build entry: bloodcat.main. Desktop entry: bloodcat_gui.main. Browser policy entry: bloodcat_web.main. The Go adapter retains upstream platform build tags and pinned feature imports. Run go list in bridge/cbor to inspect enabled platform files. No unused platform is advertised as supported.

The explicit build profile pairs BLOODCAT_RELEASE_MODE (Blood) with bloodcatRuntimeProfile (Go); isolated is the default. Release mode is built in a separate workspace. Never commit enabled release constants into development sources.