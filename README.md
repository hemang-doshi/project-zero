# Project Zero

A personal, local-first environment runtime. The current source implements the
v0.3 native macOS command center and dedicated ESP32 desk-node path from
PROJECT_ZERO_SPEC.md. The authoritative state is in `zerod`, not the app, CLI,
Codex process, or display.

## Build and test

Requires macOS, Go 1.25, Xcode command-line tools (for the Keychain bridge).

```sh
go mod download
make build
make test
```

`make test` disables module-network access and runs Go tests with the race
detector. A fresh machine must download dependencies first. The cgo bridge
uses Security.framework; there is no plaintext fallback for runtime keys.

## Run

```sh
bin/zerod --data .runtime/live
bin/zero --socket .runtime/live/zero.sock status
bin/zero --socket .runtime/live/zero.sock session start 'Project Zero'
bin/zero --socket .runtime/live/zero.sock session pause
bin/zero --socket .runtime/live/zero.sock session show
```

Node networking defaults to loopback. Use `--listen :7443` for an explicitly
enabled LAN listener. TLS always requires enrolled client certificates.
`--local-only` runs the Unix API without network identity. Default data location
when `--data` is omitted is `~/Library/Application Support/ProjectZero`.

## Pair the simulator

```sh
bin/zero-simulator --init
# Compare the displayed fingerprint, then substitute it below.
bin/zero --socket .runtime/live/zero.sock nodes pair desk-simulator \
  .runtime/simulator/node.csr VERIFIED_FINGERPRINT > .runtime/simulator/enrollment.json
bin/zero-simulator --enrollment .runtime/simulator/enrollment.json
bin/zero --socket .runtime/live/zero.sock grants set \
  '{"principal":"owner","capability":"display.render","target":"desk-simulator","state":"ALWAYS_ALLOWED"}'
bin/zero --socket .runtime/live/zero.sock grants set \
  '{"principal":"node:desk-simulator","capability":"session.toggle","target":"runtime","state":"ALWAYS_ALLOWED"}'
bin/zero-simulator
```

Press Enter in the connected simulator to send a button event. Offline input is
discarded. Starting/pausing/resuming the session queues a display update.
The simulator stores its private test identity under its ignored owner-only directory.

## Approvals and explanations

```sh
bin/zero --socket .runtime/live/zero.sock capabilities invoke desk-simulator display.render '{"project":"Hello"}'
bin/zero --socket .runtime/live/zero.sock approvals list
bin/zero --socket .runtime/live/zero.sock approvals approve INVOCATION_ID
bin/zero --socket .runtime/live/zero.sock privacy audit
bin/zero --socket .runtime/live/zero.sock events query
```

Inspect exact target/input/hash before approving. DENIED wins over a prior
approval; SESSION_ALLOWED needs an RFC3339 `expires` value. A request ID is an
idempotency key: reuse with changed input is rejected. All ordinary mutating
commands accept `--dry-run`; pairing has its own explicit verification flow.

`events replay` rebuilds the session projection without performing effects.
The audit hash chain provides local tamper evidence, not protection against
an attacker controlling the owner account.

## Development LaunchAgent

`python3 tools/launch-agent.py` generates a plist without loading it.
Use `--install` to opt in. Unload with
`launchctl bootout gui/$(id -u)/dev.projectzero.zerod`.
Keep the binary path stable while it is loaded.

## Physical firmware

Pinned ESP-IDF 5.5.2, esp_websocket_client 1.6.1, mDNS 1.9.1.
Read `docs/runbooks/hardware-recovery.md` before any flash.

```sh
source .runtime/toolchains/esp-idf/export.sh
idf.py -C nodes/esp32-desk build
idf.py -C nodes/esp32-desk -p "$ZERO_PORT" -b 115200 flash
```

The firmware initially displays its key fingerprint and accepts `CSR` over
115200-baud serial. The private key never leaves the device. Provisioning
supplies a signed enrollment certificate, CA, runtime endpoint, timestamp, and
Wi-Fi credentials over the owner-controlled USB connection.

Real hardware latency and interruption acceptance are tracked separately from
software tests. The former time-based soak gate was waived; building firmware
alone still does not establish a completed physical milestone.

## Current acceptance status

The installed release remains v0.2 build 7 while v0.3 is verified in an isolated
worktree. The signed native app and host/simulator tests pass, but the real desk
still needs the 50-command latency and Wi-Fi reconnect gates. Luna also remains
fail-closed until its repository-isolation test passes. These are release gates,
not conditions that a successful build can waive.

## v0.3 native development

The normal SwiftUI window is the main cockpit; the menu companion is limited to
status, approvals and quick focus control. The supervised Codex App Server uses
ChatGPT authentication only, with exact Luna/Sol routes and no API-key fallback.
Push-to-talk transcription is local through FluidAudio 0.15.6. See the
[v0.3 development runbook](docs/runbooks/v03-development.md); isolated runs do
not replace the installed runtime.

Release operators must also read the [v0.3 installation](docs/runbooks/v03-installation.md),
[privacy boundary](docs/runbooks/v03-privacy.md), and
[current acceptance record](docs/evidence/2026-09-09-v03-acceptance.md).
