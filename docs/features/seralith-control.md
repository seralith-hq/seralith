# Seralith Control

Seralith Control is the optional control plane for an organization. It holds
the organization's key registry and published policies, archives uploaded
attestations, verifies them against the registry, and re-evaluates them
under the current policy. It reports analytics and keeps a hash-chained
audit trail. It is available with Team, Enterprise, and Sovereign
subscriptions and is licensed under the
[Seralith Commercial License](../../ee/LICENSE). Its source is in `ee/`.

Nothing in Seralith requires it. Attestations live in `refs/notes/seralith`
beside the commits they describe, and `seralith gate` verifies a repository
with no service. Control adds coordination. `seralith commit` and
`seralith gate` read the local repository. `seralith cloud` is what talks
to Control.

## What it adds

| Capability | What it does |
| --- | --- |
| Key registry | One source of truth for which human and machine keys the organization trusts, with roles and revocation. `seralith cloud pull-trust` writes the registry to `.seralith/trust.yaml`. |
| Policy distribution | Versioned, validated policies per project. `seralith cloud pull-policy` writes the published version to `.seralith/policy.yaml`. |
| Attestation archive | Ingests DSSE envelopes, verifies them against the registry, and re-evaluates them under the current policy. |
| Analytics | Human and agent lines, usage by tool and declared model, and commits awaiting approval. |
| Audit trail | A hash-chained, verifiable record of every administrative action. |
| Operations | `/healthz`, `/readyz`, Prometheus `/metrics`, structured logs, and graceful shutdown. |

Authenticated requests send `Authorization: Bearer <token>`. `/healthz`,
`/readyz`, `/metrics`, and `POST /v1/bootstrap` do not.

## See it

The session below runs the `seralith-control` binary on the loopback
interface. Docker Compose and Kubernetes are in
[Self-hosting Seralith Control](../operations/self-hosting.md).

Start Control with a database file and a bootstrap secret:

```sh
export SERALITH_CONTROL_BOOTSTRAP_TOKEN=$(openssl rand -hex 24)
seralith-control --addr 127.0.0.1:8080 --db <db>
```

`<db>` is the SQLite file for this process. Create the organization once:

```sh
curl -sS http://127.0.0.1:8080/v1/bootstrap \
  -H "X-Bootstrap-Token: $SERALITH_CONTROL_BOOTSTRAP_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"org":"Acme Defense","slug":"acme","email":"owner@acme.dev"}' \
  | python3 -m json.tool
```

```json
{
    "org": {
        "id": "org_<id>",
        "name": "Acme Defense",
        "slug": "acme",
        "plan": "team",
        "createdAt": "2026-12-03T13:41:08.957738675Z"
    },
    "token": "srl_<redacted>",
    "user": {
        "id": "usr_<id>",
        "orgId": "org_<id>",
        "email": "owner@acme.dev",
        "role": "owner",
        "createdAt": "2026-12-03T13:41:08.957738675Z"
    }
}
```

The response is HTTP 201. `slug` is a lowercase identifier of 2 to 63
characters (`^[a-z0-9][a-z0-9-]{1,62}$`), and `email` has to contain `@`.
The server records `plan` as `team`. The `token` value, prefixed `srl_`, is
the owner credential. The samples below call it `$TOKEN`. Save it: the
response is the only time Control returns that secret.

A second bootstrap against the same database is HTTP 409, including when
the header still matches the operator secret:

```sh
curl -sS http://127.0.0.1:8080/v1/bootstrap \
  -H "X-Bootstrap-Token: $SERALITH_CONTROL_BOOTSTRAP_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"org":"Other","slug":"other","email":"owner@acme.dev"}'
```

```json
{"error":"already bootstrapped"}
```

While the variable is still set, a header that does not match it is HTTP
401:

```sh
curl -sS http://127.0.0.1:8080/v1/bootstrap \
  -H "X-Bootstrap-Token: wrong" \
  -H 'Content-Type: application/json' \
  -d '{"org":"Other","slug":"other","email":"owner@acme.dev"}'
```

```json
{"error":"invalid bootstrap token"}
```

Stop the process, unset the variable, and start it again on the same
database file:

```sh
unset SERALITH_CONTROL_BOOTSTRAP_TOKEN
seralith-control --addr 127.0.0.1:8080 --db <db>
```

Bootstrap is then refused:

```sh
curl -sS http://127.0.0.1:8080/v1/bootstrap \
  -H "X-Bootstrap-Token: unused" \
  -H 'Content-Type: application/json' \
  -d '{"org":"Other","slug":"other","email":"owner@acme.dev"}'
```

```json
{"error":"bootstrap is disabled"}
```

That response is HTTP 403.

The rest of the session uses a repository whose signing key is registered
with Control. The commit below is made with the project agent profile
`example`.

```sh
git init -b main
git config user.email dev@acme.dev
git config user.name Dev
export SERALITH_PRINCIPAL=dev@acme.dev
seralith init --name payments
```

```text
✓ Seralith initialized for payments

  config     .seralith/config.yaml
  policy     .seralith/policy.yaml
  trust      .seralith/trust.yaml
  identity   dev@acme.dev ed25519:<id>
  new key    <key-path>

Next:
  git add .seralith && git commit -m "chore: enable seralith"
  seralith ws new my-task
  seralith run --ws my-task --agent <tool>
```

Add the profile to `.seralith/config.yaml`. Its command is `example`.

```yaml
agents:
  - id: example
    name: Example
    kind: agent
    command: ["example"]
```

Replace `.seralith/policy.yaml` with the policy this session publishes:

```yaml
version: 1
humanLabels: unverified
rules:
  - id: agent-changes
    description: Agent changes need one independent approval.
    when:
      actors: [agent]
    effect: require-approval
    approvals: 1
```

```sh
git add .seralith && git commit -m "chore: enable seralith"
```

```text
[main (root-commit) <commit>] chore: enable seralith
 3 files changed, 31 insertions(+)
 create mode 100644 .seralith/config.yaml
 create mode 100644 .seralith/policy.yaml
 create mode 100644 .seralith/trust.yaml
```

Create the project. `name` uses the same slug rule as the organization.

```sh
curl -sS http://127.0.0.1:8080/v1/projects \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"payments","repository":"https://github.com/acme/payments"}' \
  | python3 -m json.tool
```

```json
{
    "id": "prj_<id>",
    "orgId": "org_<id>",
    "name": "payments",
    "repository": "https://github.com/acme/payments",
    "createdAt": "2026-12-03T13:41:09.400957595Z"
}
```

The response is HTTP 201. Register the key `seralith init` created.
`kind` is `human` or `machine` and defaults to `human`.

```sh
seralith key export > dev.pub
jq -n --rawfile publicKey dev.pub \
  '{principal:"dev@acme.dev",kind:"human",roles:["maintainer"],publicKey:$publicKey}' \
  | curl -sS -X POST http://127.0.0.1:8080/v1/keys \
      -H "Authorization: Bearer $TOKEN" \
      -H 'Content-Type: application/json' \
      --data-binary @- \
  | python3 -m json.tool
```

```json
{
    "id": "ed25519:<id>",
    "principal": "dev@acme.dev",
    "kind": "human",
    "roles": [
        "maintainer"
    ],
    "publicKey": "-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAfsJtySuuIltkmOrlmVO6fUmkzjdORI5y6K0IaA8UxKU=\n-----END PUBLIC KEY-----\n",
    "revoked": false,
    "createdAt": "",
    "createdBy": "owner@acme.dev"
}
```

The response is HTTP 201. `id` is the key id computed from `publicKey`.

Publish the policy file. The body field is `document`, the YAML bytes.

```sh
jq -n --rawfile document .seralith/policy.yaml '{document:$document}' \
  | curl -sS -X PUT http://127.0.0.1:8080/v1/projects/payments/policy \
      -H "Authorization: Bearer $TOKEN" \
      -H 'Content-Type: application/json' \
      --data-binary @- \
  | python3 -m json.tool
```

```json
{
    "version": 1,
    "document": "version: 1\nhumanLabels: unverified\nrules:\n  - id: agent-changes\n    description: Agent changes need one independent approval.\n    when:\n      actors: [agent]\n    effect: require-approval\n    approvals: 1\n",
    "digest": "84af223bb296f5472fd39062181564812963b829dddaf61c93a63d96eb73fc9a",
    "createdAt": "2026-12-03T13:41:09.455086095Z",
    "createdBy": "owner@acme.dev"
}
```

The response is HTTP 201. `digest` is the SHA-256 of those document bytes.

`example` has to be on `PATH`. In this session it wrote
`internal/retry.go`. `--model pro` records the declared model. `--no-pty`
uses pipes.

```sh
seralith ws new payments-retry
seralith run --ws payments-retry --agent example --model pro --no-pty
seralith status --ws payments-retry
seralith commit --ws payments-retry -m "feat: add a retry helper"
```

```text
✓ workspace payments-retry on seralith/payments-retry from <commit>
  <worktree>
◆ seralith example in payments-retry as agent:example(example)
◆ seralith session ses_<id> exited 0 · 1 file changed (+5 −0)
workspace payments-retry  seralith/payments-retry

SEGMENT       KIND     ACTOR                FILES   LINES
ses_<id>      session  agent:example [pro]  1 file  +5 −0

attribution agent 5 (100%)
policy
  require-approval   agent-changes (1 approval)
    Agent changes need one independent approval.
    internal/retry.go
✓ <commit> feat: add a retry helper
  attestation  <digest>
  segments     1
  attribution  agent 5 (100%)
policy
  require-approval   agent-changes (1 approval)
    Agent changes need one independent approval.
    internal/retry.go
```

Log in and upload the attestation. `seralith cloud push` posts the
repository's DSSE envelopes to
`POST /v1/projects/payments/attestations`.

```sh
seralith cloud login --url http://127.0.0.1:8080 --token "$TOKEN" --project payments
seralith cloud push
```

```text
✓ logged in to Acme Defense as owner@acme.dev (owner)
pushed 1 attestation from 1 commit (1 new)
```

`1 new` is the number of envelopes stored.

```sh
curl -sS http://127.0.0.1:8080/v1/projects/payments/stats \
  -H "Authorization: Bearer $TOKEN" \
  | python3 -m json.tool
```

```json
{
    "commits": 1,
    "humanLines": 0,
    "agentLines": 5,
    "agentShare": 1,
    "byTool": {
        "example": 1
    },
    "byModel": {
        "pro": 1
    },
    "byStatus": {
        "require-approval": 1
    },
    "untrusted": 0,
    "awaitingApproval": [
        "<commit>"
    ]
}
```

`byTool` and `byModel` count attested commits. The tool is the profile id
recorded on the session (`example`). The model is the one the operator
declared (`pro`). `awaitingApproval` lists commits whose pending rules are
not yet satisfied under the project's current policy. `untrusted` counts
change attestations that did not verify against the registry.

## How it works

### Keys and trust

Admins register human and machine keys, assign roles, and revoke them.
`POST /v1/keys` takes `principal`, `kind`, `roles`, and `publicKey`.
`POST /v1/keys/{id}/revoke` revokes a key and returns HTTP 204.

`GET /v1/trust.yaml` returns the registry in the trust-store format, with
`Content-Type: application/yaml`. Revoked keys stay in the document and are
marked revoked.

`seralith gate` loads `.seralith/trust.yaml` from the working tree, or from
the revision named by `--config-from`. Its flags are `--range`, `--base`,
`--config-from`, `--fetch`, `--remote`, `--format`, `--include-merges`, and
`--json`. A Control URL is not among them. The CLI's Control URL is the
`--url` flag of `seralith cloud login`, or the `SERALITH_CLOUD_URL`
variable. The token is `--token`, or `SERALITH_CLOUD_TOKEN`.

`seralith cloud pull-trust` fetches `GET /v1/trust.yaml` and replaces
`.seralith/trust.yaml`. The command needs a linked project even though the
registry is the organization's: pass `--project` to `seralith cloud login`,
or set `SERALITH_CLOUD_PROJECT`.

```sh
seralith cloud pull-trust
```

```text
wrote trust.yaml (1 key)
```

A job that should verify with the registry it just fetched runs
`seralith cloud pull-trust` and then `seralith gate` with no
`--config-from`. The gate reads the working-tree file. Policy on that run
is the working-tree policy as well.

`--config-from <rev>` loads both `.seralith/policy.yaml` and
`.seralith/trust.yaml` from `<rev>`, which is how the
[CI gate](./ci-gate.md) pins a pull request to the base branch. Commit the
file `pull-trust` wrote when that is the registry the base branch should
carry. A file fetched into the working tree is unused on a `--config-from`
run.

In CI the same credentials are `SERALITH_CLOUD_URL`,
`SERALITH_CLOUD_TOKEN`, and `SERALITH_CLOUD_PROJECT`. The client refuses to
send them over plain HTTP except to `localhost`, `127.0.0.1`, or `::1`.

### Policy

`PUT /v1/projects/{project}/policy` publishes a policy. The JSON body is
`{"document": "<yaml>"}`. Control parses that YAML with the same checks as
`seralith policy lint` before it stores anything. A document that fails is
HTTP 422 and is not stored.

The checks are the [policy language](../spec/policy.md) syntax rules.
`version` has to be 1. `humanLabels` is omitted, `unverified`, or
`trusted`. Each rule id is unique and matches
`^[a-z0-9][a-z0-9._-]{0,63}$`. `effect` is `allow`, `warn`, `deny`, or
`require-approval`, and `require-approval` sets `approvals` to at least 1.
`actors` values are `human` or `agent`. Each glob in `paths` and `exclude`
is a valid doublestar pattern. A field the parser does not know is
rejected.

```sh
curl -sS -X PUT http://127.0.0.1:8080/v1/projects/payments/policy \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"document":"version: 2\n"}'
```

```json
{"error":"policy: unsupported version 2"}
```

That response is HTTP 422. The version 1 policy from the session is still
the published one.

Each accepted document is stored as the next integer version for that
project, starting at 1. The row keeps the document bytes, the SHA-256 of
those bytes, the time, and the caller. Publishing the same bytes again
stores another version. `GET /v1/projects/{project}/policy` returns the
highest version as JSON. `GET /v1/projects/{project}/policy.yaml` returns
the document and sets `X-Seralith-Policy-Version` to that version. Earlier
versions remain in the database. The API returns the highest version.

The policy YAML response in this session set `Content-Type: application/yaml`
and `X-Seralith-Policy-Version: 1`. The body is the document above.

`seralith cloud pull-policy` writes that document to `.seralith/policy.yaml`
and prints the digest prefix:

```sh
seralith cloud pull-policy
```

```text
wrote policy.yaml (1 rule, sha256 84af223bb296)
```

`84af223bb296` is the first 12 characters of the digest in the publish
response.

### Attestation archive

`seralith cloud push`, or `POST /v1/projects/{project}/attestations` with
JSON `{"envelopes":[...]}`, uploads DSSE envelopes. One request accepts 1
to 1000 envelopes. Control verifies each envelope against the
organization's registry and re-evaluates a change under the project's
current policy. The HTTP response reports `results`, `stored`, and
`untrusted`. `seralith cloud push` prints the stored count, and prints an
untrusted count when it is greater than zero.

`GET /v1/projects/{project}/attestations` lists records.
`commit` selects one commit. `type` selects a predicate type, such as
`https://seralith.com/attestation/change/v1`. `envelope=true` includes each
envelope. `limit` defaults to 200; a value from 1 to 1000 is honored, and
a value above 1000 is treated as the default.

```sh
curl -sS "http://127.0.0.1:8080/v1/projects/payments/attestations?commit=<commit>&type=https://seralith.com/attestation/change/v1" \
  -H "Authorization: Bearer $TOKEN" \
  | python3 -m json.tool
```

```json
[
    {
        "digest": "<digest>",
        "commit": "<commit>",
        "predicateType": "https://seralith.com/attestation/change/v1",
        "signer": "dev@acme.dev",
        "verified": true,
        "status": "require-approval",
        "humanLines": 0,
        "agentLines": 5,
        "tools": [
            "example"
        ],
        "models": [
            "pro"
        ],
        "pendingRules": [
            "agent-changes"
        ],
        "receivedAt": "2026-12-03T13:41:09.599397435Z"
    }
]
```

`status` and `pendingRules` come from evaluating the current policy.
`tools` and `models` are what the session recorded.

### Analytics

`GET /v1/projects/{project}/stats` is the JSON in the session above.
`humanLines` and `agentLines` sum verified change attestations.
`agentShare` is agent lines divided by human plus agent lines, or 0 when
that total is 0. `byTool` and `byModel` count those commits by the recorded
tool and declared model. `byStatus` counts change attestations by the
status stored at ingest. `awaitingApproval` lists commits that still need
approval under the current policy. Stats are computed from the 1000 most
recent attestation records.

`seralith cloud stats` prints those statistics as JSON.

### Audit trail

Every administrative action is appended to a hash-chained audit trail.
`GET /v1/audit` reads it. `limit` defaults to 500; a value from 1 to 5000
is honored, and a value above 5000 is treated as the default. Each event
has `seq`, `at`, `actor`, `action`, `subject`, `data`, `prev`, and `hash`.

`GET /v1/audit/verify` recomputes the chain and returns `events`, `head`,
and `issues`. An empty `issues` list means each link matches. Run it after
restoring a backup. Owner, admin, and auditor can read both routes.

## Roles

| Role | Read | Upload attestations | Manage keys, members, policy | Read audit trail |
| --- | --- | --- | --- | --- |
| owner, admin | Yes | Yes | Yes | Yes |
| member | Yes | Yes |  |  |
| ci | Yes | Yes |  |  |
| auditor | Yes |  |  | Yes |

The bootstrap user is the owner. `POST /v1/members` adds `admin`, `member`,
`auditor`, or `ci`. Adding a `ci` member also returns a token for that
member. Any role can create and revoke its own API tokens.

## Running it

Control is a single static binary with an embedded SQLite database. It runs
in a container, a VM, or an air-gapped enclave with no outbound network
access. The binary accepts:

| Flag | Environment | Default |
| --- | --- | --- |
| `--addr` | `SERALITH_CONTROL_ADDR` | `:8080` |
| `--db` | `SERALITH_CONTROL_DB` | `seralith-control.db` |
| `--tls-cert`, `--tls-key` | `SERALITH_CONTROL_TLS_CERT`, `SERALITH_CONTROL_TLS_KEY` | unset |
| `--json-logs` | `SERALITH_CONTROL_JSON_LOGS=1` | off |
| | `SERALITH_CONTROL_BOOTSTRAP_TOKEN` | unset (bootstrap disabled) |

With a certificate and key, the process serves HTTPS. `--json-logs` emits
JSON logs. On interrupt or `SIGTERM` the process drains connections and
exits. The captured session used `--addr 127.0.0.1:8080` and a local
database file, without TLS. Compose, Kubernetes, and the certificate
flags are in the self-hosting guide.

`/healthz` returns `ok` and does not check the database. `/readyz` pings
the database and returns JSON `{"status":"ready","version":"<build>"}`.
`/metrics` is Prometheus text. The series are
`seralith_control_requests_total`,
`seralith_control_request_duration_microseconds_total`, and
`seralith_control_attestations_ingested_total`.

Requirements, Kubernetes, backups, and air-gapped installation are in
[Self-hosting Seralith Control](../operations/self-hosting.md).

## Limits

- Control is optional. Without it, trust and policy live in `.seralith/` in each repository and everything verifies offline.
- One process and one SQLite file. The server opens a single connection to that file, in WAL mode. Run one process against the file.
- The Kubernetes manifest at `deploy/kubernetes/seralith-control.yaml` sets `replicas: 1`, uses the `Recreate` strategy, and mounts a `ReadWriteOnce` volume. This build has no multi-instance or high-availability mode.
- Bootstrap creates one organization in that database. A later bootstrap is refused.
- One attestation upload accepts 1 to 1000 envelopes. Attestation lists return at most 1000 records (200 when `limit` is omitted or greater than 1000). Stats use the 1000 most recent attestation records. Audit reads return at most 5000 events (500 when `limit` is omitted or greater than 5000).

## Related

- [Architecture](../architecture.md)
- [CI gate](./ci-gate.md)
- [Policy gates](./policy-gates.md)
- [Evidence packages](./evidence-packages.md)
- [CLI reference](../cli.md)
- [Policy language](../spec/policy.md)
- [Trust store](../spec/trust-store.md)
- [Self-hosting Seralith Control](../operations/self-hosting.md)
