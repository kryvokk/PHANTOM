# Connection recovery

After startup, the session manager reopens the SAM session when its control
socket closes. Retries use exponential backoff from 1 to 30 seconds. Each
attempt has a two-minute deadline. A replacement must have the same public
destination. Pending accepts resume after recovery.

Existing streams fail when the session is lost. Sends are not automatically
retried because the peer might already have received the message. There is
no delivery acknowledgement or offline queue. Initial startup still requires
an available SAM bridge.

## Real router integration test

Start a local I2P router with SAM enabled, then run

```bash
PHANTOM_TEST_SAM=127.0.0.1:7656 go test -tags integration ./internal/transport/i2p -run TestRealI2PStream -v -count=1
```

The test creates two temporary I2P destinations and transfers a stream.
Tunnel creation and delivery may take several minutes. Without
`PHANTOM_TEST_SAM` the real-router test is skipped. Ordinary tests use local
fakes and do not establish I2P connectivity.
