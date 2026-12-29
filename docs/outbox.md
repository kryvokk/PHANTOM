# Outgoing queue

The CLI saves outgoing history and a pending message in one SQLite transaction.
A background worker tries pending messages and backs off up to one minute
after failures. Pending messages survive application restarts. Retries reuse
the message ID, allowing the recipient to reject duplicates.

A successful stream write removes the pending item. This is not a delivery
acknowledgement. A disconnect after the write can still lose the message.
Authenticated delivery receipts and retry-until-ack are future work.
The queue contains plaintext message content in the private SQLite database.
