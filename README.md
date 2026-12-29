# PHANTOM

**An educational peer-to-peer messenger built with Go and I2P.**

PHANTOM is a hands-on open-source project for learning how applications communicate
over the I2P network. It combines a terminal messenger with a modular Go core,
covering network sessions, cryptographic identities, message framing, persistence,
and reliable delivery.

## Features

- I2P streaming through the SAM v3.1 bridge.
- Persistent I2P destinations and separate messaging keys.
- Encrypted messages using HPKE and Ed25519 signatures.
- Explicitly trusted contacts identified by public-key fingerprints.
- SQLite message history and persistent replay detection.
- An outgoing queue with retries and authenticated delivery receipts.
- Automatic SAM session recovery after disconnection.

## Getting started

### Requirements

- Go 1.27.5 or a compatible newer toolchain.
- A running I2P router with SAM enabled, such as i2pd.
- A local SAM endpoint, configured by default at `127.0.0.1:7656`.

On Arch Linux or BlackArch, install i2pd with

```bash
sudo pacman -Syu i2pd
sudo systemctl enable --now i2pd
```

Check the service and SAM listener

```bash
systemctl status i2pd --no-pager
ss -ltn | grep 7656
```

If SAM is disabled, enable it in the i2pd configuration used by your service.
Keep the SAM listener bound to loopback. See the
[official SAM documentation](https://i2p.net/en/docs/api/samv3/).

### Run PHANTOM

```bash
git clone https://github.com/kryvokk/PHANTOM.git
cd PHANTOM
go run ./cmd/phantom -config configs/phantom.example.yaml
```

The first launch creates local keys and a SQLite database. I2P tunnel creation
may take a few minutes. Use `-identity PATH` to run a separate identity from
a private directory.

### CLI commands

| Command | Purpose |
| --- | --- |
| `card FILE` | Export your public keys and I2P destination. |
| `add NAME FILE FINGERPRINT` | Add a contact after verifying their fingerprint. |
| `contacts` | List trusted contacts. |
| `send FINGERPRINT TEXT` | Queue an encrypted message. |
| `history FINGERPRINT` | View recent conversation history. |
| `quit` | Exit the messenger. |

Verify a contact's fingerprint and destination over an independent trusted
channel before importing their card. See [CLI guide](docs/cli.md) for details.

## Project structure

```text
cmd/phantom/           Application entry point
internal/app/           Application lifecycle
internal/cli/           Interactive terminal and delivery worker
internal/config/        YAML configuration and validation
internal/identity/      I2P private-key storage
internal/secure/        Signing, encryption, and secure frames
internal/protocol/      Message format and validation
internal/storage/       SQLite persistence and outgoing queue
internal/transport/i2p/ SAM sessions and streaming
configs/                Example configuration
docs/                   Design and operational notes
```

The core is separated from the terminal interface to support a future GUI.

## Testing

```bash
go test ./...
go vet ./...
go test -race ./...
```

To test a real I2P stream with two temporary destinations

```bash
PHANTOM_TEST_SAM=127.0.0.1:7656 go test -tags integration ./internal/transport/i2p -run TestRealI2PStream -v -count=1
```

This test requires a running router and may take several minutes.

## Security and scope

PHANTOM is an educational project. Private keys, message history, and queued
messages are stored **unencrypted at rest**. Protect the local data directory
and its backups. The current encryption design does not provide forward
secrecy against compromise of a recipient's long-term key. A delivery receipt
confirms storage by the recipient application, not that the message was read.

See [secure messaging](docs/secure-messaging.md),
[connection recovery](docs/connection-recovery.md), and
[outgoing delivery](docs/outbox.md) for design details and limitations.

## Development

Contributions and technical feedback are welcome. Use a feature branch, add
tests for behavior changes, and run the checks above before submitting changes.
