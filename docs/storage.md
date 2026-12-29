# SQLite storage

The storage package uses modernc.org/sqlite (no C toolchain required).
Open a database inside a private directory. Schema migrations run on open.
The store manages explicitly trusted contact keys, bounded history queries,
and durable replay markers. Pass the store as the replay guard to
secure.Identity.Open after retrieving the sender's trusted key.

The database and message history are plaintext at rest. Protect the device
and its backups. The application does not yet open the store or manage
contact approval in the CLI.

Replay marking and saving history are currently separate operations. A crash
between them can leave a marked message without a history entry. A future
receive pipeline should commit the marker and history in one transaction.
Replay markers are retained indefinitely.
