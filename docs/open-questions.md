# Open questions

Points that were not fully determined by the documentation and that were resolved conservatively
while implementing the task. Each entry names the decision that was taken and asks for confirmation.

## P17 — Android packet model, encoding, validation, fingerprint

### Field order of the encoded JSON

`docs/protocol.md` §3 shows the fields in the order `v, uid, name, level, state, seq, interval`,
but it does not state that the order is part of the contract. The receiver parses JSON objects, so
the order does not matter for it.

**Decision:** the encoder writes the fields in the documented order. The `org.json` reference
implementation used by the JVM unit tests stores its members in a hash map and does not preserve
the insertion order, so `PacketEncoder` writes the object text itself, using `org.json` for the
quoting of the string values. Both platforms therefore produce byte-identical datagrams.

**Question:** should the field order be declared as part of the protocol contract in
`docs/protocol.md` §3, so that the two implementations can be compared byte by byte?

### Leading zeros in an IPv4 part

`docs/android.md` §3 requires an IPv4 literal whose parts are 0–255. It does not say whether a
part with a leading zero (`010.0.0.1`) is allowed. Some resolvers read such an address as octal.

**Decision:** a part with a leading zero is rejected. The plain decimal form is the only accepted
one.

**Question:** is the stricter reading acceptable, or should `010.0.0.1` be accepted as `10.0.0.1`?

### Name trimming and the stored value

`docs/android.md` §3 says the device name is trimmed and 1–32 characters long, but it does not say
whether the trimmed or the untrimmed name is stored and sent in the packet. The Go receiver trims
the name itself (`desktop/internal/protocol`, `cleanName`).

**Decision:** the trimmed name is stored and sent, so that the sender and the receiver agree on the
value. `Validation.trimmedName` returns it.

### Whitespace that is trimmed from a name

The Go receiver trims with `strings.TrimSpace`, which removes Unicode whitespace. The Kotlin
`String.trim()` removes only characters with code point at most 32 (space and control characters).

**Decision:** the Kotlin side trims with `Char.isWhitespace()`, which follows the Unicode
definition and is close to `strings.TrimSpace`.

**Question:** should the exact set of trimmed characters be fixed by the documentation?

### Name length and the public key of `Validation`

`docs/architecture.md` §4 lists `MAX_NAME_CHARS = 32` and `PORT_RANGE = 1024..65535` as constants
of both sides, but it does not give them a Kotlin name. They are exposed as `MAX_NAME_CHARS`,
`MIN_PORT` and `MAX_PORT` in `Validation`.

### Test vectors in the unit tests

The JVM unit tests run with the module directory `android/app` as the working directory, so the
shared vectors are read from `../../testdata/protocol/`. A few alternative paths are tried as well,
so that the tests also work when they are started from another directory.

**Question:** should the paths to the shared vectors be fixed by the documentation
(`docs/protocol.md` §8 or `docs/android.md` §9), so that the Go and the Android tests read the
same files in the same way?
