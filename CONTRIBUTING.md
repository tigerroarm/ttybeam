# Contributing to TTYBeam

English | [Chinese](CONTRIBUTING.zh-CN.md)

TTYBeam is small, so the contribution process stays direct: open an issue describing the
problem, then send a focused pull request. Discuss protocol, encryption, or permission changes
before a PR; do not change the wire format silently.

## Local development

Go 1.26.11+, Node.js 22+, and npm are required.

```bash
# CLI
go test ./...
go build -o bin/ttybeam ./cmd/ttybeam

# site and browser viewer
cd site
npm ci
npm run dev

# relay
cd relay
npm ci
npm run check
```

Real terminal behavior needs real testing. When changing input, output, reconnect, or raw
mode, manually verify at least:

1. `ttybeam share` is writable by default, accepts input, creates sessions, and switches
   between them.
2. `ttybeam share --read-only` can watch all sessions but cannot type or change the
   workspace.
3. A writable viewer can close only viewer-created terminals; the initial terminal closes
   only with the whole workspace.
4. The 25th terminal and 9th browser connection are rejected.
5. Chinese input and Enter work with a mobile soft keyboard.
6. A browser reconnect restores workspace state and terminal snapshots.
7. Closing the host invalidates the room immediately.
8. `ttybeam wave share` attaches other panes in the current Wave workspace, and a
   browser-created terminal appears in Wave.
9. `ttybeam wave join` opens a web pane in another Wave window and joins the same share.

## Pull requests

- Keep one problem per PR and include reproduction steps and verification commands.
- Keep the English README and English docs in English. Keep Chinese README and docs in
  Chinese. Code identifiers, protocol fields, and commit messages may be English.
- Explain why an existing dependency cannot cover a new dependency.
- Do not commit secrets, real share links, `.env` files, build artifacts, or `node_modules`.
- Do not weaken the security boundary. `--read-only` must remain watch-only. Writable input,
  creation, and close operations still require the input key and host-side checks.
- Commands and URLs in documentation must work. Do not use undeployed placeholder services.

## Commit messages

Conventional Commits are preferred:

```text
feat(cli): add read-only workspace links
fix(viewer): recover after relay reconnect
docs: explain Wave Terminal integration boundary
```

## Protocol changes

When `PROTOCOL.md` changes, update the Go and browser test vectors. A breaking change must
increment the protocol version and include a migration note.

## Releases

A semantic-version tag starts a release:

```bash
./release/check-version.sh 0.2.0
git add .
git commit -m "release: v0.2.0"
git push origin main
git tag -a v0.2.0 -m "TTYBeam v0.2.0"
git push origin v0.2.0
```

`check-version.sh` verifies the CLI, site, relay, and changelog versions. The release
workflow reruns tests and static checks, builds four platform archives, verifies checksums,
publishes a GitHub Release, builds Homebrew bottles for Apple Silicon and Intel macOS, and
installs the published artifact once. To update `tigerroarm/homebrew-tap`, set
`HOMEBREW_TAP_TOKEN` to a token with write access to that repository. Without it, the
release still publishes, but the tap step is skipped. A push to `main` also runs the Pages
and relay deployment checks.

## Security

Do not post exploit details in a public issue. Reporting instructions are in
[SECURITY.md](SECURITY.md).

## License

By contributing, you agree that the contribution is released under Apache-2.0.
