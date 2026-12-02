# Getting started

This guide takes you from a fresh repository to a gated, attested pull request
in about ten minutes.

## Install

```sh
git clone https://github.com/seralith-hq/seralith.git seralith && cd seralith
make bootstrap release-build
sudo install bin/seralith /usr/local/bin/
seralith version
```

Requirements: git 2.40+, Linux or macOS. Building from source requires Go 1.26+
and Node.js 26+ with pnpm.

## 1. Initialize a repository

```sh
cd ~/code/your-service
seralith init
```

`seralith init` creates three files that you commit:

| File | Purpose |
| --- | --- |
| `.seralith/config.yaml` | Project name, workspace bootstrap, custom agent profiles |
| `.seralith/policy.yaml` | Rules the gate enforces; start from the secure defaults |
| `.seralith/trust.yaml` | Public keys allowed to sign attestations and approvals, with roles |

Your private key is created at `~/.config/seralith/keys/default.pem` and never
leaves your machine. Add a project agent profile to `.seralith/config.yaml`,
then commit:

```yaml
agents:
  - id: example
    name: Example
    kind: agent
    command: ["example"]
```

```sh
git add .seralith && git commit -m "chore: enable seralith"
```

## 2. Work in parallel

Create one workspace per task. Each is a git worktree on its own branch, so any
number of agents and humans can work at once without stepping on each other.

```sh
seralith ws new payments-retry
seralith ws new docs-refresh

seralith run --ws payments-retry --agent example
seralith run --ws docs-refresh --agent example --model pro
```

Or open the workbench and run them side by side in the browser:

```sh
seralith serve --open
```

Edits you make yourself, in any editor, inside the workspace directory are
attributed to you automatically:

```sh
cd "$(seralith ws path payments-retry)"
$EDITOR internal/payments/retry.go
```

## 3. Review what happened

```sh
seralith status --ws payments-retry
```

Session and segment identifiers in the example are elided as
`<session-id>` and `<segment-id>`.

```
workspace payments-retry  seralith/payments-retry

SEGMENT       KIND     ACTOR                  FILES    LINES
<session-id>  session  agent:example          2 files  +10 −0
<segment-id>  manual   human:you@example.com  1 file   +2 −0

attribution agent 10 (83%) · human 2 (16%)
policy
  require-approval   security-critical-review (1 approval from security)
    Agent changes to security-critical code need independent human approval.
    internal/crypto/backoff.go
```

## 4. Commit with an attestation

```sh
seralith commit --ws payments-retry -m "feat(payments): retry failed captures"
seralith sync push
git push origin seralith/payments-retry
```

The commit carries a signed in-toto attestation in `refs/notes/seralith`
recording every segment, line-level attribution, and the policy decisions in
effect.

## 5. Approve and gate

A reviewer holding the required role approves the change:

```sh
seralith approve seralith/payments-retry --role security -m "retry backoff reviewed"
seralith sync push
```

CI verifies the whole branch and fails closed:

```sh
seralith gate --base origin/main --config-from origin/main --fetch --format github
```

## 6. Answer "who wrote this?"

```sh
seralith blame internal/payments/retry.go --rev seralith/payments-retry --summary
# 7 lines · human 2 (28%) · agent 5 (71%)
```

## 7. Hand evidence to an assessor

```sh
seralith evidence export --range v1.4.0..v1.5.0 -o evidence-v1.5.0.zip
seralith evidence verify evidence-v1.5.0.zip
```

See [Evidence packages](features/evidence-packages.md).

## Next steps

- Tune [.seralith/policy.yaml](spec/policy.md) for your codebase
- Add the [GitHub Action](integrations/github-actions.md) to protect `main`
- Read the [threat model](security/threat-model.md) to understand guarantees
