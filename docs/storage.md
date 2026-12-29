# SQLite storage

The storage package uses modernc.org/sqlite (no C toolchain required).
Open a database inside a private directory. Schema migrations run on open.
The store manages explicitly trusted contact keys, bounded history queries,
and durable replay markers. Pass the store as the replay guard to
secure.Identity.Open after retrieving the sender's trusted key.

The database and message history are plaintext at rest. Protect the device
and its backups. The CLI opens the store and requires explicit fingerprint verification when
adding contacts.

The CLI verifies and decrypts incoming messages before calling Store.Receive.
That method commits the replay marker and history entry in one transaction.
Replay markers are retained indefinitely.
