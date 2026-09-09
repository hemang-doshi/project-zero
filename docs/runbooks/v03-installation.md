# v0.3 installation and rollback

The installed v0.2 build 7 is production until every v0.3 release gate passes.
Do not use this runbook to waive the physical desk, Luna isolation, microphone,
permission-retention, or rollback checks.

## Preflight

From `codex/v03-native-app`, verify a clean intended diff and run:

```sh
make test
swift test --package-path apps/macos
bash tools/test-firmware.sh
python3 tools/release-gen.py --check
python3 tools/schema-gen.py --check
python3 tools/build-macos.py
python3 tools/test-macos-memory.py --seconds 120 --max-mib 256
codesign --verify --deep --strict .runtime/v03-build/Zero.app
python3 tools/install-release.py upgrade --source .runtime/v03-build/Zero.app --dry-run
```

Confirm the bundle reports product `0.3.0`, build `0.3.0-1`, executable
`ZeroApp`, identifier `dev.projectzero.menu`, and `LSUIElement=false`. Verify the
installed Codex toolchain is exactly `0.153.4` and authenticated through ChatGPT.

## Upgrade

Only after the remaining gates are recorded as passed, run the same installer
without `--dry-run`. It stops the old `ZeroMenu`, preserves the stable bundle and
LaunchAgent identities, creates a recovery snapshot, replaces the app atomically,
and starts `ZeroApp`. It does not flash the desk.

Verify the installed runtime, CLI, app, and desk separately. A source manifest or
successful build is not installed-version evidence. Recheck Accessibility,
Automation, microphone permission, pause/resume delivery, and `zero doctor`.

## Rollback

Inspect the retained target first:

```sh
python3 tools/install-release.py rollback --dry-run
```

A real rollback restores the retained application and consistent database
snapshot. Later history may therefore be absent from the restored database.
Never replace signing identities, delete permission databases, erase firmware,
or discard paired keys to make rollback appear successful.
