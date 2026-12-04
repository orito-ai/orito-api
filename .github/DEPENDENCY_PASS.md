Monthly dependency pass for orito-api. Each row is a Claude Code skill that opens a
pull request for review as usual. Run them from a clone of this repository, in this
order: the Go version first, because the other updates are checked against it.

- [ ] Go version (`go` and `toolchain` lines of go.mod): `claude /update-go`
- [ ] Go modules, and cybozu/protobuf in go.mod and buf.yaml: `claude /update-go-deps`
- [ ] aqua-managed tools (buf, govulncheck, ruff, npm, Node.js), the registry ref
      and aqua itself: `claude /update-aqua-deps`
- [ ] Test tools aqua cannot install (ajv, tsc, Java, google-java-format):
      `claude /update-tools`
- [ ] GitHub Actions: `claude /update-actions-deps`

Every skill chooses only releases published at least 72 hours ago, and reviews the
upstream changes before it updates anything. Every action, GitHub's own included, is
pinned to a commit SHA.

When a pin stays behind this month, note both versions and the reason in a comment.
A ticked box with no pull request behind it otherwise looks the same whether the pin
was current or the update was put off.

Close this issue once every box is ticked, or once the remaining work has moved to an
issue of its own.
