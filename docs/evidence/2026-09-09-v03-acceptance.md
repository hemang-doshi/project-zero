# v0.3 native command center acceptance — 2026-09-10

Status: **functional fixing pass installed and verified; waiting at the user's
approval gate before visual redesign.** Luna isolation and the remaining manual
release matrix are not complete.

| Gate | Status | Evidence |
| --- | --- | --- |
| Go race/unit and Python suite | Passed | Fresh `make test` |
| Swift package and native policy tests | Passed | 25 tests; one environment-gated live socket test skipped in the normal suite |
| ESP host tests and ESP-IDF 5.5.2 build | Passed | Fresh `bash tools/test-firmware.sh` |
| Generated release/schema bindings | Passed | Product/build 0.3.0/0.3.0-1; protocol 0.1, render 0.2, DB 2 |
| Signed native bundle and upgrade | Passed | Strict code-sign, dry-run, signed production upgrade and health check; rollback snapshot `1788979394527114000` |
| Native launch memory | Passed after P0 fix | [Incident evidence](2026-09-09-v03-native-memory.md); fresh 120-second run peaked at 140.8 MiB under 256 MiB |
| Settings/reopen/responsive shell | Passed | Native UI inspection and full installed quit/relaunch; no new crash report |
| Project task grouping/inspector | Passed | Project Zero expanded with three exact-path tasks; Inbox collapsible; contextual inspector populated |
| ChatGPT auth/model advertisement | Passed | Installed Codex 0.153.4: ChatGPT, no API key, five selectable models with advertised efforts |
| Luna repository/sentinel isolation | Blocked | Luna routing remains fail-closed; model advertisement alone is not isolation proof |
| Local voice install/persistence | Passed | 595 MiB FluidAudio cache recognized after full quit/relaunch; doctor reports installed |
| Physical microphone capture | Passed in basic path | 12-second PTT capture stopped/transcribed, no crash, no PCM/WAV/CAF/M4A retained |
| Full voice/manual matrix | Pending | Bundled PCM accuracy, permission denial and hotkey-conflict checks remain |
| Physical 50-command latency | Passed | 50/50, no loss/duplicates, all attempt 1; render p95 276.7 ms/max 383.4 ms; result p95 506.3 ms/max 1,644.5 ms |
| Authenticated reconnect | Passed | Five-second daemon outage; authenticated node restored 3.986 s after restart; cold boot 9.523 s |
| Installed rollback rehearsal | Pending | Snapshot exists and automated rollback tests pass; full production rollback was not exercised |

The physical test used the exact app-partition firmware left on the ESP32. The
serial trace contained 50 result acknowledgments and no queue overflow. Earlier
diagnostic runs that forced Wi-Fi reassociation failed the 10-second gate and were
rejected; the accepted implementation rebuilds only the failed authenticated
socket while the Wi-Fi state machine handles genuine association loss.

Installed doctor reported a healthy runtime, physical desk online, FluidAudio
0.15.6 installed, ChatGPT auth, no API key, five models and zero pending Codex
approvals. Native inspection showed Settings working, the model choices, project
tasks, contextual inspector, desk online/acknowledged and the main app reopening.

Production history, grants, database, paired keys, Keychain signing/authority and
device provisioning were preserved. The app is left open for user approval. Do
not begin the design pass or claim Luna isolation complete from this evidence.
