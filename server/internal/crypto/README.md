# crypto

Key hierarchy, envelope encryption and the recovery kit (spec §12.4, OPEN-07).

- `keymount.go`: the master key on a separate key mount; startup rules; rotation files.
- `envelope.go`: XChaCha20-Poly1305 seal and open.
- `keyring.go`: master key, per-group key-encryption keys, data keys per group and class; rotation.

- `stream.go`: sealed backup streams (chunked, tamper and truncation proof).
- `kit.go`: recovery kit export, open and import (passphrase, Argon2id).
