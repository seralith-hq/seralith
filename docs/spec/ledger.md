# Ledger

Status: **Stable (v1)**

The audit ledger is a JSON Lines file. Each entry commits to the hash of the
previous entry. A checkpoint is an entry whose Ed25519 signature covers the
sequence and hash of the entry it follows.

The file is local state at `<git-common-dir>/seralith/ledger.jsonl`. A clone
does not include it.

## File

One JSON object per line, UTF-8, terminated by `\n`. Empty lines are ignored
and do not affect sequence numbers. A line that is not a JSON object is an
error from verification, not a listed issue.

## Entry

| Field | JSON | Description |
| --- | --- | --- |
| `seq` | `seq` | `1` for the first entry, then one greater than the previous entry |
| `time` | `time` | RFC 3339 timestamp, as encoded by Go's `time.Time` |
| `type` | `type` | Event type. A checkpoint uses `ledger.checkpoint` |
| `actor` | `actor` | Omitted when empty. For a checkpoint, the signing key id |
| `subject` | `subject` | Omitted when empty. For a checkpoint, the signed head |
| `data` | `data` | JSON value, omitted when empty |
| `prev` | `prev` | Previous entry's `hash`, or 64 zero hex digits for the first entry |
| `hash` | `hash` | SHA-256 of the canonical encoding, hex |

The 64 zero hex digits are the genesis hash.

## Canonical hash

`hash` is the hex SHA-256 of the entry's canonical encoding. The encoding is
Go's `encoding/json` of the entry after `hash` is set to `""`. The `hash`
field is present as an empty string. It has no `omitempty`.

When `data` is non-empty, it is compacted with JSON whitespace removed before
that encoding. Empty `actor`, `subject`, and `data` are omitted. `time` uses
Go's default `time.Time` JSON encoding.

## Checkpoint

A checkpoint entry has type `ledger.checkpoint`. Its `data` object is:

| Field | JSON | Required value |
| --- | --- | --- |
| `seq` | `seq` | Sequence of the previous entry |
| `head` | `head` | Hash of the previous entry |
| `keyid` | `keyid` | Key id of the signer |
| `sig` | `sig` | Signature, standard base64 |

The signed message is the raw bytes

```text
seralith-ledger-checkpoint:v1:<seq>:<head>
```

`<seq>` is the decimal `data.seq`. `<head>` is `data.head`. The signature is
Ed25519 over those bytes. It is not a DSSE envelope.

`sig` is standard base64 as in RFC 4648: the standard alphabet, `=` padding,
no carriage return, no line feed, and padding bits set to zero.

The checkpoint entry itself binds those values:

| Entry field | Required value |
| --- | --- |
| `seq` | `data.seq + 1` |
| `prev` | `data.head`, which is also the previous entry's hash |
| `actor` | `data.keyid` |
| `subject` | `data.head` |

The signed message does not include the checkpoint entry's `time`. Verification
has no signed timestamp to compare, so `time` is not a checkpoint field check.

## Verification

Given the ledger file and a trust store:

1. Read the file from the start. For each non-empty line, parse one entry.
2. The first entry has `seq` 1 and `prev` equal to the genesis hash. Each
   later entry has `seq` one greater than the previous entry and `prev` equal
   to that entry's `hash`.
3. Recompute the canonical hash. It must equal `hash`.
4. For an entry of type `ledger.checkpoint`, parse `data` and require the
   checkpoint field rules above. Decode `sig` as canonical standard base64
   and verify it under the trust-store key named by `data.keyid`.
5. Count `tailEntries` as the number of entries after the last checkpoint
   entry. `tailEntries` is 0 when the file is empty, when it contains no
   checkpoint, or when the last entry is a checkpoint.

A checkpoint whose key is not in the trust store, or whose trust-store entry
is revoked, is counted and listed in `untrustedCheckpointKeys`. It is not a
signature failure, and it is not verified. With no trust store, no checkpoint
signature is verified.

`issues` collects sequence gaps, broken links, hash mismatches, malformed
checkpoints, checkpoint field mismatches, signatures that are not canonical
base64, and signatures that do not verify under a trusted key. The chain is
intact when `issues` is empty. A non-zero `tailEntries` does not add an issue.

`anchored` means all of the following:

- `issues` is empty
- there is at least one checkpoint
- every checkpoint was verified under a trusted key
- `tailEntries` is 0, so the last entry is a checkpoint

`seralith ledger verify` prints `tampered` when `issues` is not empty and
exits 1. It prints `unanchored` when the chain has no issues and `anchored`
is false, and exits 0. `--strict` also exits 1 when the ledger is not
anchored. It prints `intact` when the ledger is anchored.

The report JSON uses `entries`, `head`, `checkpoints`,
`verifiedCheckpoints`, `tailEntries`, `anchored`,
`untrustedCheckpointKeys`, and `issues`.

Verification reads that file and the trust store passed to it. It does not
take an expected head from outside the file, and it does not compare the file
with another copy. `anchored` and `tailEntries` describe the file that was
read. The checkpoint signature covers `data.seq` and `data.head` only.

## Worked example

Trust the following key as `alice@example.com`, kind `human`. Its key id is
`ed25519:674cd54f3b433ecbdcacf7996f322731`.

```text
-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAZUKLXKRRh68k6jVr+vsqoSOaLdu87/g0Jezclun9+zM=
-----END PUBLIC KEY-----
```

Two entries. Entry 2 is a checkpoint over entry 1. The signature is over the
bytes `seralith-ledger-checkpoint:v1:1:5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80`.

```jsonl
{"seq":1,"time":"2026-03-01T12:00:01Z","type":"session.started","actor":"human:alice","subject":"s1","data":{"n":1},"prev":"0000000000000000000000000000000000000000000000000000000000000000","hash":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80"}
{"seq":2,"time":"2026-03-01T12:00:02Z","type":"ledger.checkpoint","actor":"ed25519:674cd54f3b433ecbdcacf7996f322731","subject":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","data":{"seq":1,"head":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","keyid":"ed25519:674cd54f3b433ecbdcacf7996f322731","sig":"dUibIvhw6R6MLYHy4B98YtSltvC2qEnPMNmKtbG+JCUDgrutEUwJEKBs9KEpTuYD4uUZBR7BUHBWY45W+N/vDQ=="},"prev":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","hash":"2dfbafcaea4614e80690d03b1495a7e98e169efd0bad0277c30ded8e5894399e"}
```

Verification with that trust store reports:

```json
{
  "entries": 2,
  "head": "2dfbafcaea4614e80690d03b1495a7e98e169efd0bad0277c30ded8e5894399e",
  "checkpoints": 1,
  "verifiedCheckpoints": 1,
  "tailEntries": 0,
  "anchored": true
}
```

The checkpoint entry's `prev`, `actor`, and `subject` match `data.head` and
`data.keyid`, and `data.seq` is the previous entry's sequence. The last entry
is that checkpoint, so `tailEntries` is 0 and the ledger is anchored.

Appending one more entry leaves the checkpoint valid and the chain intact.
The last entry is not a checkpoint:

```jsonl
{"seq":3,"time":"2026-03-01T12:00:03Z","type":"session.ended","actor":"human:alice","subject":"s1","prev":"2dfbafcaea4614e80690d03b1495a7e98e169efd0bad0277c30ded8e5894399e","hash":"c75101a8b4468e331db2de732483b00ff346d742f4bf8618c7031d9e724f1e60"}
```

```json
{
  "entries": 3,
  "head": "c75101a8b4468e331db2de732483b00ff346d742f4bf8618c7031d9e724f1e60",
  "checkpoints": 1,
  "verifiedCheckpoints": 1,
  "tailEntries": 1,
  "anchored": false
}
```

`issues` is empty. `anchored` is false because one entry follows the
checkpoint. `seralith ledger verify` reports `unanchored`. `--strict` exits 1.
A later checkpoint over entry 3 makes the last entry a checkpoint again and
the ledger anchored.
