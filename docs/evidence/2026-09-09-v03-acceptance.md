# v0.3 native command center acceptance — 2026-09-09

Status: **implementation complete enough for isolated evaluation; production
release blocked by physical and security gates.** Production remains v0.2 build 7.

| Gate | Status | Evidence |
| --- | --- | --- |
| Go race/unit and Python installer suite | Passed | `make test` |
| Swift package and native policy tests | Passed | 19 tests; live owner-socket test is run separately against isolated data |
| ESP host tests and ESP-IDF 5.5.2 build | Passed | `bash tools/test-firmware.sh`; no flash performed |
| Generated release/schema bindings | Passed | product/build 0.3.0/0.3.0-1; protocol 0.1, render 0.2, DB 2 |
| Signed native bundle | Passed | stable identifier/signing identity, `ZeroApp`, `LSUIElement=false`, FluidAudio/Hermes notices present |
| Native launch memory | Passed after P0 fix | [incident evidence](2026-09-09-v03-native-memory.md); fresh 120-second run peaked at 144.6 MiB under the 256 MiB ceiling |
| Live native snapshot and long poll | Passed in isolated runtime | Signed app rendered online with one Unix-socket connection, ChatGPT/no-API-key state, tasks, and an empty skill list; owner-socket Swift test passed |
| ChatGPT auth and exact model advertisement | Passed in isolated runtime | Codex 0.153.4 reported ChatGPT, Luna/Sol exact, no API key/pay-as-you-go; no real turn was started |
| Luna repository/sentinel isolation | Blocked | Luna remains visibly disabled; deterministic commands and confirmed Sol tasks remain available |
| Local voice fixtures and physical microphone/hotkey | Pending | policy/unit coverage passes; model acquisition, fixture WER, permission denial and live hotkey need manual acceptance |
| 50-command desk latency | Pending | require zero loss/duplicates, p95 ≤1 s, max ≤2 s on the physical desk |
| Authenticated Wi-Fi interruption/reconnect | Pending | require explicit queued/offline state and restoration within 10 s |
| Installed upgrade/permissions/rollback | Pending | installer dry-run and bundle verification pass; no production mutation performed |

Host and simulator results must not be presented as physical desk acceptance.

Fresh final software verification used the exact commands from the approved plan:
`make test`, the 19-test Swift suite (one environment-gated test skipped there
and then passed separately against the isolated owner socket), firmware host and
ESP-IDF build, release/schema checks, renderer tests, installer tests, signed
bundle verification, installer dry-run, and the memory guard. No firmware was
flashed and production was not installed or modified.
