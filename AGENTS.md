# Agent instructions

## This repository is public

Everything committed here, and everything written to GitHub about it, is
publicly visible. That includes code, comments, docs, test data, commit
messages, branch names, PR titles and descriptions, review comments and
issues.

Never include references to private or internal material:

- **Private repositories**: no names, URLs, paths, file names or code copied
  from any private repository, including repositories in other organizations.
  Only public repositories may be linked or named.
- **Internal documents**: no links to or quotes from internal wikis, design
  docs, tickets, chat threads, spreadsheets or drives, and no titles or IDs
  that identify them.
- **Internal infrastructure**: no internal hostnames, service names, account
  or project IDs, endpoints, or environment details.
- **Secrets**: no credentials, tokens or keys, real or example-looking.

If a change was motivated by internal context, describe the change on its
own merits (what it does and why it is correct) without pointing at the
internal source. If something cannot be explained without internal
context, leave it out and ask the maintainer.

Before committing or opening a PR, re-read the diff, the commit message and
the PR description for anything on the list above.

## Go version

Keep the `go` line in `go.mod` at the version that
`github.com/cybozu/protobuf` requires. When you update that module, set the
line to the module's own `go` line. The SDK repositories run `orito-sdkgen`
and `orito-mock` with `go run`, so a higher version makes them need a newer
Go than their own code does.
