# Outgoing queue and delivery receipts

The CLI saves outgoing history and a pending message in one SQLite transaction.
A background worker retries failures with backoff up to one minute. Pending
messages survive restarts. Every retry preserves the original message ID.

After committing an incoming message, the recipient returns an encrypted,
signed receipt referencing that ID on the same stream. The sender removes
the pending item only after verifying the receipt against the pinned peer key.
If a receipt is lost, the recipient recognizes the identical stored message
and sends another receipt without duplicating history.

A receipt confirms storage by the recipient application, not that a person
read the message. Older clients without receipt support cannot complete
delivery. The queue contains plaintext message content in the private database.
