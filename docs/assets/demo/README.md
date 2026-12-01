# Terminal demos

Two recordings of the `seralith` binary, made with
[VHS](https://github.com/charmbracelet/vhs) tapes. Each tape sources
`setup.sh`, which creates a throwaway git repository and a new signing key,
then runs real commands. Nothing in the GIFs is mocked or edited by hand.

| Tape | GIF | What it shows |
| --- | --- | --- |
| `authorship.tape` | `authorship.gif` | A workspace worktree, a manual edit, a session under the repository's `example` profile, the signed change attestation stored in `refs/notes/seralith`, and that note read back |
| `gate.tape` | `gate.gif` | `seralith gate` passing on a change from the `worker` profile, then failing because a protected path written by the `example` profile has no approval |

`example` and `worker` are the project agent profiles from the getting-started
guide and the approved-tools recipe. `seralith run` launches those profile
commands with no extra arguments. `example` appends to `retry.go`, and on the
`auth` workspace it writes `internal/auth/token.go`. `worker` writes
`retry.go`. Session and segment identifiers in a GIF are the ones the binary
generated while that tape ran.

## Re-render

From the repository root, with `vhs`, `ttyd`, and `ffmpeg` on `PATH`:

```sh
make demo
```

`make demo` builds `bin/seralith` from this checkout and runs both tapes with
that binary. Keys and repositories are created under `/tmp` at record time.
Commit the new GIFs when command output changes.
