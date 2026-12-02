# Evidence packages

`seralith evidence export` writes a signed zip archive for a range of commits:
the gate report, the attestations in the range, the policy and trust store
from the working tree, the tools recorded on agent segments, the audit ledger,
and a control mapping. `seralith evidence verify` checks, offline, that the
archive is intact and that a trusted key signed it.

Seralith produces evidence. Assessors decide compliance.

## See it

The segment below was committed and tagged `v2.4.0`. The parent of that
commit is `v2.3.0`. The actor is the project agent profile `example`. The
session identifier is elided as `ses_<id>`.

```sh
seralith status --ws payments-retry
```

```text
workspace payments-retry  seralith/payments-retry

SEGMENT       KIND     ACTOR          FILES   LINES
ses_<id>  session  agent:example  1 file  +4 −0

attribution agent 4 (100%)
policy no rules triggered
```

```sh
seralith evidence export --range v2.3.0..v2.4.0 -o evidence-v2.4.0.zip
```

```text
✓ wrote evidence-v2.4.0.zip (11 files, gate pass)
```

```sh
seralith evidence verify evidence-v2.4.0.zip --trust .seralith/trust.yaml
```

```text
verified  evidence-v2.4.0.zip range=v2.3.0..v2.4.0 files=9 signed=true
```

The export line counts every member of the zip. `files=` on verify is the
manifest list, which leaves out `manifest.json` and `manifest.sig.json`.

## What is in a package

| File | Contents |
| --- | --- |
| `gate-report.json` | Gate report for the range |
| `attestations/<commit>.jsonl` | Every note envelope on that commit, one compact JSON object per line. Written only when the commit has at least one. `<commit>` is the full commit hash |
| `policy.yaml`, `trust.yaml` | Bytes of `.seralith/policy.yaml` and `.seralith/trust.yaml` from the working tree. Empty when the file is missing |
| `ai-usage.json` | Tools, versions, declared models, and operators recorded on agent segments, with segment, line, and commit counts |
| `ledger.jsonl`, `ledger-verify.json` | A copy of the audit ledger and its verification report, taken at export time |
| `controls.json` | The compliance mapping |
| `report.md` | Human-readable summary and control table |
| `manifest.json` | SHA-256 and size of each hashed file above, sorted by path. This file and `manifest.sig.json` are not in that list |
| `manifest.sig.json` | DSSE signature over the exact `manifest.json` bytes |

## How it works

### Export

Export runs the gate over the range with clean merge commits skipped, the
same rule as `seralith gate` without `--include-merges`. It has no flag to
include those merges. The range status is stored as `gateStatus`: `pass`,
`warn`, or `fail`. A clean merge is `skipped` on that commit inside the gate
report. That per-commit status does not set `gateStatus` to `skipped`. When
every commit in the range is a skipped clean merge, `gateStatus` is `pass`.

The export flags are `--range` and `-o` / `--out`. Export reads
`.seralith/policy.yaml` and `.seralith/trust.yaml` from the working tree,
evaluates the gate with those files, and stores those bytes in the package.
It has no `--config-from` flag and no flag that loads either file from a
revision.

Check out the commit at the end of the range, the release tag, and export
from that working tree. The policy and trust in the package are then the
ones committed on that revision. A dirty working tree is what gets packaged.

Attestations are read from the local `refs/notes/seralith` ref, including
approval and rejection envelopes stored on a commit in the range. Export
does not fetch that ref, so it has to already be in the repository. A commit
with no notes gets no `attestations/<commit>.jsonl` member.

The manifest lists every hashed member with its SHA-256 digest and size,
sorted by path, and records:

| Field | Value |
| --- | --- |
| `type` | `https://seralith.com/evidence/v1` |
| `project` | Project name |
| `range` | The range passed to export |
| `generated` | Generation time, UTC |
| `generator` | `seralith` followed by the binary's version |
| `gateStatus` | `pass`, `warn`, or `fail` |
| `files` | Hashed members, sorted by path |

`manifest.sig.json` is a DSSE envelope with payload type
`application/vnd.seralith.evidence-manifest+json`. Its payload is the
`manifest.json` bytes, byte for byte. It uses the same DSSE rules as commit
attestations ([attestation spec](../spec/attestation.md#dsse)).

### Verify

`seralith evidence verify` prints `verified` and exits 0 only when:

- `manifest.sig.json` is present, parses as DSSE, has payload type
  `application/vnd.seralith.evidence-manifest+json`, and its payload equals
  `manifest.json`;
- that signature verifies under the trust store at threshold 1, so one
  accepted signature is enough;
- every file listed in the manifest is present and its digest matches.

A missing file is printed as `missing: <path>`. A different digest is
printed as `hash mismatch: <path>`. `--json` reports the same paths in the
`missing` and `mismatch` arrays. When any check fails, the command prints
`invalid` and exits 1.

Verification reads the archive and a trust store. It does not use the
network, and it does not open the repository the package came from. Pass
`--trust` when the current directory is not a Seralith project. Inside a
project, an omitted `--trust` uses that project's trust store.

### What verify does not check

Verify proves the package is intact and signed by a trusted key. It does
not re-run the gate or re-check the ledger. A package can verify while its
gate report or its ledger report records a failure, so read `gateStatus` and
`report.md` for the result, and run `seralith gate` on the range for a fresh
verdict.

## Mapping to frameworks

`controls.json` is the [compliance mapping](../compliance/mapping.md).
Examples of what a package supports:

| Framework | Requirement | Evidence in the package |
| --- | --- | --- |
| NIST SP 800-218 | PS.3.1 Archive release provenance | A signed package per release range |
| NIST SP 800-218 | PW.7.2 Perform and record review | Signed approvals and rejections in `attestations/<commit>.jsonl`; the gate's record of them in `gate-report.json` |
| DoWI 8430.01 | Records of models, versions and tools | `ai-usage.json` |
| EU Cyber Resilience Act | Annex I Part II vulnerability handling and documentation | Attribution and packages per release |

## Reference

- [Evidence package spec](../spec/evidence.md): archive layout, manifest fields and verification rules
- [CLI reference](../cli.md): `evidence export` and `evidence verify`
- [The CI gate](./ci-gate.md): what the gate checks on each commit
