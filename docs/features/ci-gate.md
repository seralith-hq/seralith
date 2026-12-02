# CI gate

`seralith gate` verifies the commits in a range before they merge. It checks
signatures against the trust store, re-derives the tree chain, checks declared
paths against git's diff, evaluates policy again with the policy file it
loaded, and counts signed approvals. It exits 1 when a check fails, so a
required status check rejects the pull request.

## See it

A compliant change passes, then a protected path with no approval fails.

![seralith gate passing on a compliant change, then failing because a protected path has no approval](../assets/demo/gate.gif)

## How it works

### What the gate checks

For each commit in the range, other than a merge the gate skips, the checks
are the [verification algorithm](../spec/attestation.md#verification-algorithm):

| Check | Failure means |
| --- | --- |
| A change attestation exists, and its subject is this commit | The commit has no change attestation |
| The signature verifies under the trust store, and an accepting key's principal is the attestation's committer | The signature is not trusted, or the signer is not the committer |
| The attested commit, tree, and parents equal the commit's | The attestation describes a different commit |
| Segments chain from the first parent's tree to the commit tree | The segments do not reach the commit tree, so the commit contains unobserved changes |
| Every path in that diff, including a rename's old path, is declared by a segment | A change is not declared by any segment |
| Policy, evaluated again with the policy file the gate loaded | A rule denies the change |
| Approvals counted for that policy | The review requirement is unmet, or a counted reviewer rejected the change |

A commit with no parents chains from the empty tree. Lines a path adds beyond
what its segments declare are attributed to every actor that declared the
path. That extra attribution is not, by itself, a failure.

By default a merge commit is skipped when its tree equals one parent's tree,
or the conflict-free result of merging its two parents. Any other merge,
including one that resolves conflicts, needs its own change attestation.
`--include-merges` requires an attestation on every merge commit. A skipped
merge is counted as skipped.

An approval counts when all of the following hold. The conditions are the
same ones [Policy gates](./policy-gates.md) describes:

- The signature verifies under the trust store the gate is using, and the
  accepting key is a human key whose principal is the approver.
- If the rule names `roles`, the approval's role is one of them, and the key
  holds that role. A rule with no `roles` accepts any counted approval.
- If the approval lists rules (`--rule`), the decision's rule is one of them.
- The approver is not the committer, unless that rule sets
  `allowSelfApproval: true` (the default is `false`). The committer is the
  principal on the change attestation.

A rejection that meets those conditions fails the gate.

An approval of the tip commit, stored on that commit, applies to every commit
in the range. An approval stored on an earlier commit counts only for that
commit.

### Re-derive, don't trust

The gate does not use the policy decisions stored in an attestation. It
compares the attested commit, tree, parents, and segment chain with git,
checks the declared paths against git's diff, and evaluates the policy file
it was given. A tighter rule applies to commits that are not merged yet.

### Policy and trust come from the base branch

`--config-from <rev>` loads both `.seralith/policy.yaml` and
`.seralith/trust.yaml` from `<rev>` and uses those in place of the files in
the working tree. If either file is missing there, or cannot be parsed, the
command fails. In CI that revision is the base branch, so a pull request
cannot loosen the rules or the trust store it is judged by. A reviewer's
public key has to be in the base branch's trust store for their approval to
count.

### Choosing the range

- `--range a..b` verifies the commits in `a..b`. When `--range` and `--base`
  are both set, `--range` is the range that is verified.
- `--base <rev>` means `<rev>..HEAD` when `--range` is omitted. The default
  base is `origin/main`, so `HEAD` has to be the branch under review, as it
  is in CI.

After `seralith ws new` the primary checkout stays on the base branch, so
`--base origin/main` is an empty range. The text report prints
`no commits in range`, and the command exits 0. From that checkout, name the
workspace branch: `--range origin/main..seralith/<workspace>`.

### Attestations travel in git notes

Attestations live in `refs/notes/seralith`. Developers publish them with
`seralith sync push`. The gate reads the local notes ref, so that ref has to
be present before the gate can see the attestations.

`seralith gate --fetch` fetches `refs/notes/seralith` from the remote named by
`--remote` (the default is `origin`). That is the only ref it fetches. When
the local notes ref is missing, the fetched ref becomes it. When the local
ref already exists, the fetched notes are merged in with git's
`cat_sort_uniq` strategy. If the fetch fails, the command prints a warning
and continues with the notes it already has.

### Output and exit codes

`--format` takes `text` (the default), `json`, `markdown`, or `github`.
`--json` selects `json`.

With `github`, each problem is printed as an `::error::` workflow command and
each warning as a `::warning::` command, titled `Seralith gate` plus the
commit. GitHub Actions shows those commands as annotations. When
`GITHUB_STEP_SUMMARY` is set, the markdown report is appended to that file,
which is the job summary. The text report is printed as well.

| Result | Exit code |
| --- | --- |
| Every commit passes | 0 |
| A `warn` rule matched, and nothing failed | 0, with status `warn` |
| Any commit fails a check | 1 |
| No commits in range | 0 |

The `no commits in range` line is the text report. `github` prints that
report too. `markdown` and `json` exit 0 for an empty range and carry the
same status without that sentence.

## Use it

Locally, with `HEAD` on the branch under review, against the base branch's
policy:

```sh
seralith gate --base origin/main --config-from origin/main
```

```text
seralith gate origin/main..HEAD  pass

pass   fcc80239186f feat: add retry helper

1 pass · 0 warn · 0 fail · 0 skipped   lines: agent 3
```

A commit created with `git commit` has no change attestation. The same
command fails that commit:

```text
seralith gate origin/main..HEAD  fail

fail   06d033bc8c19 docs: add a readme note
       ✗ no change attestation

0 pass · 0 warn · 1 fail · 0 skipped   lines: none
```

The first command exited 0. The second exited 1.

### GitHub Actions

```yaml
# .github/workflows/seralith.yml
name: Seralith
on:
  pull_request:

permissions:
  contents: read

jobs:
  gate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: seralith-hq/seralith@v0.1.0
        with:
          version: latest
```

The action installs `seralith` and verifies its checksum, fetches the base
branch and `refs/notes/seralith` with git, and runs:

```sh
seralith gate --range origin/<base>..HEAD --config-from origin/<base> --format github
```

`<base>` is the `base` input, which defaults to the pull request's base
branch. `format` defaults to `github`, so results appear as annotations and
in the job summary. `include-merges: true` adds `--include-merges`. The fetch
is the action's own git step, separate from `seralith gate --fetch`. If that
fetch fails, the action warns and the gate still runs.

Mark the **Seralith** check as required in branch protection.

### GitLab CI

See [GitLab CI](../integrations/gitlab-ci.md). The job fetches the target
branch and `refs/notes/seralith`, runs the gate with `--format markdown`, and
keeps `seralith-gate.md` as an artifact (`when: always`).

## What the gate does not guarantee

Whether a change was written by a person or an agent is recorded by the
committer's own Seralith, so a human label is a claim made by the party it
benefits. `humanLabels` decides how much policy relies on that claim. The
default is `unverified`, and omitting the field behaves the same way.

A rule targets agents when its `actors` include `agent`, or when it names no
`actors` and filters on `tools`, `toolsNotIn`, or `models`. Under
`unverified`, a rule that targets agents and names `paths` also applies to
human-labeled changes to those paths. A `deny` that matches only those
human-labeled paths becomes one independent approval, and roles named on the
rule still apply. If an agent change matches that same rule, the decision
stays `deny` and lists the agent paths. Rules without `paths`, such as a
line-count threshold, are not extended to human-labeled changes.

See [Policy gates](./policy-gates.md) and the
[threat model](../security/threat-model.md).

## Related

- [Policy gates](./policy-gates.md)
- [Authorship tracking](./authorship-tracking.md)
- [Evidence packages](./evidence-packages.md)
- [Architecture](../architecture.md)
- [CLI reference](../cli.md)
- [Attestation format](../spec/attestation.md)
- [GitHub Actions](../integrations/github-actions.md)
- [GitLab CI](../integrations/gitlab-ci.md)
- [Threat model](../security/threat-model.md)
