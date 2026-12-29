# I2P transport

The `internal/transport/i2p` package opens a SAM 3.1 streaming session. A
session owns its control socket; closing it cancels pending operations and
closes its streams. Each stream has its own SAM connection.

`Open(ctx, address, timeout)` uses the timeout for TCP connection and
greeting. Session creation can take a minute or longer while the router builds
tunnels. Bound it with the supplied context if needed. `Dial` and `Accept`
use their contexts to cancel opening or waiting for a stream. The caller must
close returned connections.

The default Open function uses a transient destination. OpenWithKey restores a
persistent destination. The application stores the private key in a private
local file without encryption. Destination() returns the public address. Do not treat this address alone
as proof of a peer's identity.

A local I2P router with SAM enabled is required for real traffic. Java I2P may
require enabling SAM in its client settings. Keep the SAM listener on loopback.
Unit tests use a local fake SAM bridge and do not verify I2P network delivery.

Protocol reference: https://i2p.net/en/docs/api/samv3/
