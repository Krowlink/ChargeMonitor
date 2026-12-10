# Protocol

Version 1. One UDP datagram carries one status message. IPv4 only.

## 1. Transport

- UDP, destination port **8888** by default (configurable on both sides; allowed range 1024–65535).
- The receiver binds `0.0.0.0:<port>`.
- Target address on the sender:
  1. **Auto (default):** subnet broadcast address computed from the Wi-Fi IPv4 address and prefix length (`ip | ~mask`).
  2. If sending to the subnet address throws an `IOException`, retry once to `255.255.255.255`. UDP gives no delivery confirmation, so a packet silently dropped by the network is not detected.
  3. **Manual:** a user-supplied IPv4 literal (unicast).
- The sender sets `SO_BROADCAST` and binds the socket to the Wi-Fi `Network`, so traffic does not leave through mobile data or a VPN tunnel. The Wi-Fi network is requested by transport type only; internet access or network validation is **not** required (local networks without internet must work).

## 2. Datagram framing

The first byte selects the format:

| First byte | Format |
|---|---|
| `0x7B` (`{`) | Plaintext UTF-8 JSON object |
| `0x01` | Sealed box: `0x01` followed by a libsodium `crypto_box_seal` output (32-byte ephemeral public key + ciphertext + 16-byte tag) of the UTF-8 JSON |
| anything else | Dropped (`bad_format`) |

Datagrams larger than 1024 bytes are dropped (`too_large`). Typical plaintext size is below 200 bytes; the sealed box adds 48 bytes.

## 3. Message schema (v1)

```json
{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7","level":73,"state":"charging","seq":1042,"interval":300}
```

The order of the fields is not significant for the receiver; the Android sender writes them in the order shown above.

| Field | Type | Rules |
|---|---|---|
| `v` | integer | Must be `1`. Other values are dropped (`bad_field`). |
| `uid` | string | Canonical lowercase UUID, 36 chars (`8-4-4-4-12` hex). |
| `name` | string | 1–32 Unicode characters after trimming; no control characters. |
| `level` | integer | 0–100. |
| `state` | string | One of `charging`, `full`, `not_charging`, `discharging` (exact, lowercase). |
| `seq` | integer | ≥ 0. Starts at 0 when the sender service starts and increases by 1 per packet. Diagnostic only; not used for ordering or replay protection. |
| `interval` | integer | Seconds between heartbeats the sender intends to keep (currently 300). Used for offline detection; the receiver clamps it to 10..3600. |

### 3.1 `state` values

`state` describes the power situation and is never derived from `level`. Mapping from the Android battery status (`BatteryManager.EXTRA_STATUS`):

| Android status | `state` | Meaning |
|---|---|---|
| `BATTERY_STATUS_CHARGING` | `charging` | Plugged in and charging |
| `BATTERY_STATUS_FULL` | `full` | Plugged in and fully charged |
| `BATTERY_STATUS_NOT_CHARGING` | `not_charging` | Plugged in but not charging (for example a charge limit or thermal protection) |
| `BATTERY_STATUS_DISCHARGING`, `BATTERY_STATUS_UNKNOWN` | `discharging` | Running on battery (unknown is treated as discharging) |

### 3.2 Parsing rules (receiver)

- Parse strictly: the top level must be a JSON object; field types must match exactly (no numeric strings, no floats where integers are required).
- **Unknown fields are ignored** (forward compatibility). Missing required fields → `bad_field`.
- Invalid JSON → `bad_json`.
- Any validation failure drops the datagram silently (no response) and increments a counter.

## 4. Sender behavior

- Send immediately when the service starts.
- Send when `level` or `state` differs from the last sent values; coalesce events so that two sends are at least 1 s apart (the latest state wins).
- Send a heartbeat every 300 s regardless of changes.
- Send once when the Wi-Fi network becomes available again after being lost, or when its address configuration changes.
- Never send while stopped, and never send without Wi-Fi.

## 5. Receiver behavior

Pipeline for each datagram:

1. Per-source-IP rate limit (10 packets/s sustained, burst 20) → else `rate_limited`.
2. Size check → `too_large`.
3. Look at the first byte:
   - `{`: if "accept only encrypted" is on → `plaintext_rejected`; otherwise continue.
   - `0x01`: open the sealed box with the PC private key → on failure `decrypt_failed`.
   - anything else → `bad_format`.
4. Parse and validate the JSON → `bad_json` / `bad_field`.
5. Update the registry (below).

### 5.1 Registry rules

- Key = `uid`. Stored fields: `name`, `level`, `state`, `seq`, `interval` (clamped), `source_ip`, `last_seen` (arrival time on the PC).
- A known `uid` is updated in place (name and source IP may change).
- A new `uid` when 100 devices are stored: evict the offline entry with the oldest `last_seen`; if no entry is offline, drop the packet (`registry_full`).
- **Offline:** `now − last_seen > 3 × interval`. Offline entries stay visible (greyed, last known level, "last seen") until removed by the user or evicted.
- **Display name:** `name`; if two or more devices share the same name, show `name (xxxx)` where `xxxx` = first 4 hex characters of `uid`.

### 5.2 Drop counters

`rate_limited`, `too_large`, `bad_format`, `plaintext_rejected`, `decrypt_failed`, `bad_json`, `bad_field`, `registry_full`. The dashboard shows these counters; a growing `decrypt_failed` usually means a wrong public key on a phone.

## 6. Encryption (optional)

- Algorithm: sealed box (`crypto_box_seal`): X25519 + XSalsa20-Poly1305 with an ephemeral sender key. Go: [`nacl/box`](https://pkg.go.dev/golang.org/x/crypto/nacl/box) `SealAnonymous` / `OpenAnonymous`. Android: [Lazysodium](https://github.com/terl/lazysodium-android) `cryptoBoxSeal` ([libsodium docs](https://doc.libsodium.org/public-key_cryptography/sealed_boxes)).
- The PC generates one X25519 key pair on first start and stores it in the config file (`desktop.md` §3).
- The public key is shown on the dashboard as standard base64 (32 bytes → 44 characters). The user copies it to each phone. An empty key on the phone means plaintext mode. A non-empty key that is not valid base64 of 32 bytes is rejected by the app (`android.md` §3).
- **Fingerprint:** first 6 bytes of SHA-256 over the raw 32-byte public key, uppercase hex in groups of 4 (`A1B2-C3D4-E5F6`). Shown on the dashboard and in the Android app after the key is entered; the user compares them.
- Regenerating the key on the PC invalidates all phones until the new public key is entered.

**Protects:** confidentiality against sniffing, and against a fake receiver that answers a broadcast (it cannot decrypt).
**Does not protect:** sender authenticity (the public key is not secret) and replay. Metadata (source IP, size, timing) remains visible.

## 7. Versioning

The `v` field is the schema version. A receiver drops unknown versions. An incompatible change increments `v`; additive changes keep `v = 1` and rely on ignored unknown fields.

## 8. Test vectors (`testdata/protocol/`)

- `valid_packets.json`: plaintext packets that must be accepted, with the expected parsed result (including every `state` value).
- `invalid_packets.json`: packets that must be rejected, each with the expected drop reason: bad JSON, wrong types, `level` 101, unknown `state`, name too long or empty, bad UUID, `v` = 2, oversized, wrong first byte.
- `sealed_box_vector.json`: a fixed X25519 key pair (base64), a plaintext message and a ciphertext produced by libsodium that **both** the Go and the Android tests must decrypt to that message; also the expected fingerprint of the public key. This guards cross-platform compatibility. The file documents how it was generated.
