# CLI messenger

Start a local I2P router with SAM enabled, then run

```bash
go run ./cmd/phantom -config configs/phantom.example.yaml
```

The first run creates the SAM key, message keys and SQLite database in the
private directory containing the identity file. Use `-identity PATH` to
choose that file. Separate instances need separate private directories.

Commands

- `card FILE` exports your public keys and I2P destination to a new file.
- `add NAME FILE FINGERPRINT` imports a contact after you verify the
  fingerprint through an independent trusted channel. Verify the destination
  with the contact as well. Names and file paths cannot contain spaces.
- `contacts` lists trusted contacts and fingerprints.
- `send FINGERPRINT TEXT` sends one encrypted message.
- `history FINGERPRINT` shows up to 100 recent records.
- `quit` exits.

Only messages from previously added keys are accepted. A successful send
means the stream accepted the bytes, and does not confirm delivery. There
is no offline queue or delivery receipt. Keys and history are unencrypted
at rest. Protect the private directory and backups.

The local pipe test exercises the message pipeline. Real I2P delivery still
requires a running router and two independently configured instances.
Replay marking and history saving are separate writes, so a crash between
them can lose a history entry.
