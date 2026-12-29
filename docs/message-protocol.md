# Message protocol v1

A frame consists of a four-byte unsigned big-endian JSON byte length followed
by that many UTF-8 bytes. The maximum encoded frame size is 65,536 bytes.
The JSON object contains `version` (1), `id` (16 random bytes as lowercase
hex), `sent_at` (RFC 3339 timestamp), and `text` (1–16,384 UTF-8 bytes).
JSON escaping can increase the encoded size beyond the frame limit.

Read one frame at a time with protocol.Read. After an invalid frame, close
the stream because framing may no longer be synchronized. Serialize writes
to a shared stream. Network callers should set deadlines to avoid indefinitely
blocked reads and writes.

This format provides framing and validation only. It does not authenticate
senders, prevent replay, or encrypt message content. Do not rely on the
message ID or timestamp as proof of authenticity.
