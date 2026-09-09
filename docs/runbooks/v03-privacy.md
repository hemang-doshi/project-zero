# v0.3 privacy and model boundary

- `zerod` is the only authority. `ZeroApp` uses the owner-only Unix socket and
  never reads Codex databases, rollout files, desktop sockets, tokens, or auth
  storage.
- Codex App Server `0.153.4` accepts ChatGPT-backed authentication only. Zero
  neither requests nor stores an API key and has no pay-as-you-go fallback.
- Deterministic Zero commands do not invoke a model. Luna remains disabled until
  the adversarial isolation gate proves that its empty private workspace cannot
  read registered repositories or forbidden sentinels. Sol receives only the
  explicitly selected registered repository, workspace-write access, network off
  by default, and user-routed approvals.
- Voice capture is push-to-talk. Audio is converted to 16 kHz PCM in memory and
  never written to disk; only the final transcript is retained. FluidAudio model
  download is an explicit cancellable action under
  `Application Support/ProjectZero/models`.
- Skill evolution stores references to evidence from Zero-owned tasks, immutable
  skill artifacts, benchmark metadata, and lineage. Codex remains the transcript
  and tool-history source of truth. Evolution, activation, rollback, and global
  promotion are separate explicit actions; there is no monitor or automatic call.
- Diagnostics expose model availability and bounded quota percentages/timestamps,
  but redact account IDs, credit IDs, tokens, prompts, transcripts, and audio.
  Daemon logs rotate at 2 MiB with five retained generations.
