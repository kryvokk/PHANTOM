<div align="center">

# ◈ PHANTOM

### Peer-to-peer messaging over I2P

An educational Go project exploring private communication, network programming,
cryptographic identities, and reliable message delivery.

![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)
![I2P](https://img.shields.io/badge/Network-I2P-5845A2)
![SQLite](https://img.shields.io/badge/Storage-SQLite-003B57?logo=sqlite&logoColor=white)
![Interface](https://img.shields.io/badge/Interface-CLI-24292F)
![Scope](https://img.shields.io/badge/Project-Educational-orange)

[Overview](#-overview) · [Technology](#-technology-stack) · [Quick start](#-quick-start) · [CLI](#-cli-guide) · [Architecture](#-architecture) · [Security](#-security) · [Testing](#-testing)

</div>

---

## 🌐 Overview

**PHANTOM** is a modular terminal messenger built to study how Go applications
can communicate through the I2P network. It uses a local SAM bridge to establish
streams between I2P destinations and a separate cryptographic layer to authenticate
and encrypt messages.

The project brings several real-world engineering topics together in one codebase

- **Networking** — SAM handshakes, streaming, session lifetimes, and reconnection.
- **Cryptography** — Ed25519 signatures, HPKE encryption, and pinned contact keys.
- **Persistence** — SQLite migrations, message history, and a durable outbox.
- **Reliability** — signed delivery receipts, retries, and replay detection.
- **Architecture** — independently testable packages that can support a future GUI.

PHANTOM is intended for learning and experimentation. Review the security
limitations below before using it for sensitive communication.

## ✨ Features

| Feature | Implementation |
| --- | --- |
| I2P transport | SAM v3.1 streaming and session recovery |
| Identity | Persistent I2P destination and separate messaging keys |
| Secure messages | HPKE encryption with Ed25519 signatures |
| Contacts | Explicit public-key fingerprint verification |
| History | Local SQLite storage |
| Delivery | Persistent retry queue and authenticated receipts |
| Replay protection | Incoming messages and replay markers committed together |
| Interface | Interactive terminal commands |

## 🛠 Technology stack

| Technology | Role |
| --- | --- |
| ![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white) | Application core, concurrency, networking |
| ![I2P](https://img.shields.io/badge/I2P-5845A2) | Peer-to-peer network |
| ![SAM](https://img.shields.io/badge/SAM-v3.1-6750A4) | Router bridge and streaming |
| ![SQLite](https://img.shields.io/badge/SQLite-003B57?logo=sqlite&logoColor=white) | Contacts, history, replay markers, outbox |
| ![HPKE](https://img.shields.io/badge/HPKE-X25519%20%2B%20AES--256--GCM-2E7D32) | Message encryption |
| ![Ed25519](https://img.shields.io/badge/Signatures-Ed25519-2E7D32) | Message authentication |
| ![YAML](https://img.shields.io/badge/Config-YAML-CB171E) | Configuration files |
| ![Testing](https://img.shields.io/badge/Tests-Go%20testing-00ADD8?logo=go&logoColor=white) | Unit, integration, and race checks |

## 🚀 Quick start

### 1. Prerequisites

- Go **1.27.5** or a compatible newer toolchain, as specified in `go.mod`.
- An I2P router with the SAM bridge enabled, such as **i2pd**.
- A local SAM TCP endpoint, normally `127.0.0.1:7656`.

On Arch Linux or BlackArch, install and start i2pd

```bash
sudo pacman -Syu i2pd
sudo systemctl enable --now i2pd
```

Check the service and listener

```bash
systemctl status i2pd --no-pager
ss -ltn | grep 7656
```

If SAM is disabled, enable the `[sam]` section in the configuration used by
your i2pd service and restart it. Keep the listener bound to `127.0.0.1`.
See the [SAM specification](https://i2p.net/en/docs/api/samv3/).

### 2. Run the messenger

```bash
git clone https://github.com/kryvokk/PHANTOM.git
cd PHANTOM
go run ./cmd/phantom -config configs/phantom.example.yaml
```

The first launch creates local keys and a SQLite database. Tunnel creation
can take several minutes. Use `Ctrl+C` or `quit` to exit.

### 3. Connect two local instances

Open two terminals in the project directory. Each instance needs its own
private directory.

**Terminal A**

```bash
go run ./cmd/phantom -identity "$HOME/.config/phantom-test-a/identity.key"
```

**Terminal B**

```bash
go run ./cmd/phantom -identity "$HOME/.config/phantom-test-b/identity.key"
```

In the PHANTOM prompt, export a card from each instance

```text
card /home/YOUR_USER/.config/phantom-test-a/alice.json
```

```text
card /home/YOUR_USER/.config/phantom-test-b/bob.json
```

Replace `YOUR_USER` with your Linux username. Exchange the cards and compare
the fingerprints printed by each instance through a trusted channel. Verify
the I2P destinations as well.

In terminal A, add Bob using his actual fingerprint

```text
add Bob /home/YOUR_USER/.config/phantom-test-b/bob.json BOB_FINGERPRINT
send BOB_FINGERPRINT Hello from PHANTOM!
```

In terminal B, add Alice using her actual fingerprint

```text
add Alice /home/YOUR_USER/.config/phantom-test-a/alice.json ALICE_FINGERPRINT
```

Add both contacts before sending. Replace the uppercase placeholders with
the complete fingerprints. Delivery may take time while I2P builds tunnels.

## 💻 CLI guide

| Command | Description |
| --- | --- |
| `card FILE` | Export a new public contact card |
| `add NAME FILE FINGERPRINT` | Pin a verified contact key |
| `contacts` | List trusted contacts and fingerprints |
| `send FINGERPRINT TEXT` | Queue an encrypted message |
| `history FINGERPRINT` | Show up to 100 recent records |
| `quit` | Exit the application |

See the [CLI guide](docs/cli.md) and [delivery design](docs/outbox.md).

## 🧩 Architecture

```mermaid
flowchart TD
    Entry["cmd/phantom"] --> App["Application core"]
    App --> CLI["CLI"]
    App --> Config["Configuration"]
    CLI --> Secure["Secure messaging"]
    CLI --> Storage["SQLite storage"]
    CLI --> Transport["I2P transport manager"]
    Secure --> Protocol["Message protocol"]
    Transport --> SAM["Local SAM bridge"]
    SAM --> Network["I2P network"]
```

The application core manages startup and shutdown. The CLI uses the secure
messaging, storage, and transport packages to exchange messages. Keeping these
responsibilities separate leaves room for a future graphical interface.

### Repository layout

```text
cmd/phantom/             Application entry point
internal/app/            Application lifecycle
internal/cli/            Terminal commands and delivery worker
internal/config/         YAML loading and validation
internal/identity/       I2P key persistence
internal/secure/         Encryption and signatures
internal/protocol/       Message format and validation
internal/storage/        SQLite persistence and outbox
internal/transport/i2p/   SAM sessions and streaming
configs/                 Example configuration
docs/                    Design and operational guides
```

## ⚙️ Configuration

The optional YAML file controls logging and the local SAM endpoint.

```yaml
log:
  level: info
i2p:
  sam_address: "127.0.0.1:7656"
  connect_timeout: 10s
```

Supported log levels are `debug`, `info`, `warn`, and `error`.
Unknown fields and invalid values are rejected. Without `-config`, the
application uses its defaults.

## 🧪 Testing

Run the standard checks

```bash
go test ./...
go vet ./...
go test -race ./...
```

Run the opt-in test against a real local I2P router

```bash
PHANTOM_TEST_SAM=127.0.0.1:7656 go test -tags integration ./internal/transport/i2p -run TestRealI2PStream -v -count=1
```

This test creates two temporary destinations and transfers a stream.
It requires a working SAM bridge and network connectivity.

## 🔐 Security

PHANTOM is an educational implementation and has not undergone an independent
security audit.

- Verify contact fingerprints and destinations through a trusted channel.
- Private keys, history, and queued messages are **unencrypted at rest**.
- Keep the data directory and backups private.
- Static recipient keys do not provide forward secrecy against later key compromise.
- A delivery receipt confirms application storage, not that a person read the message.

Read the [secure messaging notes](docs/secure-messaging.md),
[storage notes](docs/storage.md), and
[connection recovery guide](docs/connection-recovery.md) for design details.

## 🤝 Development

Contributions and technical feedback are welcome. Work in a feature branch,
include tests for behavior changes, and run the checks above before submitting
changes.
