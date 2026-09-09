# v0.3 native command center development

The installed v0.2 runtime is production. Use a separate directory and socket
for all v0.3 verification, and never start a second daemon against production
data.

## Build and inspect

```sh
python3 tools/build-macos.py
codesign --verify --deep --strict .runtime/v03-build/Zero.app
python3 tools/install-release.py upgrade \
  --source .runtime/v03-build/Zero.app --dry-run
```

The bundle must report product `0.3.0`, build `0.3.0-1`, executable `ZeroApp`,
bundle identifier `dev.projectzero.menu`, and `LSUIElement=false`. Its Resources
directory contains the FluidAudio bundle/license and the Hermes-derived skill
provenance notice.

## Isolated runtime

Choose a new private temporary directory. Substitute that exact path below;
do not point these commands at `~/Library/Application Support/ProjectZero`.

```sh
.runtime/v03-build/Zero.app/Contents/MacOS/zerod \
  --local-only \
  --data /tmp/project-zero-v03-acceptance.EXAMPLE \
  --codex "$HOME/Library/Application Support/ProjectZero/toolchains/codex-0.153.4/codex"

.runtime/v03-build/Zero.app/Contents/MacOS/zero \
  --socket /tmp/project-zero-v03-acceptance.EXAMPLE/zero.sock doctor

open .runtime/v03-build/Zero.app --args \
  --socket /tmp/project-zero-v03-acceptance.EXAMPLE/zero.sock
```

`doctor` must show ChatGPT authentication, no API key, exact Luna/Sol model
availability, bounded quota summary when available, FluidAudio 0.15.6, and the
isolated data/socket paths. Luna being advertised does not enable Luna routing;
the classifier remains unavailable until the adversarial isolation gate passes.

The development and installed bundles intentionally share the stable bundle
identifier. After UI verification, terminate the process whose executable path
is under `.runtime/v03-build` and confirm that only the installed
`~/Applications/Zero.app` processes remain. Do not rely on the bundle identifier
alone when selecting a process during parallel development/production checks.

Voice model download is an explicit in-app action. Assets live under the
selected user's `Application Support/ProjectZero/models` directory. Audio stays
in memory and only the final transcript is retained.

## Verification and release gates

```sh
make test
swift test --package-path apps/macos
bash tools/test-firmware.sh
python3 tools/release-gen.py --check
python3 tools/schema-gen.py --check
python3 tests/test_desk_layout.py
```

Before production installation, also complete the real 50-command pause/resume
latency run, authenticated Wi-Fi interruption/recovery test, microphone/hotkey
acceptance, Luna forbidden-file isolation test, and an installed rollback test.
Do not touch the separate display-band investigation during this work.

### Native memory regression gate

Build the signed app and run the guarded launch smoke before any install:

```sh
python3 tools/build-macos.py
python3 tools/test-macos-memory.py --seconds 120 --max-mib 256
```

This launches only `ZeroApp` against a nonexistent socket in a fresh temporary
directory. It terminates the process if resident memory crosses the ceiling.
The Parakeet model is not loaded by this gate and cannot explain a failure.
