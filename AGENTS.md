# AGENTS.md

Guide for AI agents (and humans in a hurry) working in this repository.

## What this is

Coffer is an encrypted git remote: a remote helper (`git-remote-coffer`)
that lets unmodified git push to and clone from a passphrase-protected vault
directory on a secondary or removable disk. Linux, Windows, and macOS are
first-class; VSCode works because git works.

**Current state: v1.0.0 is the stable release** (live in the Homebrew
tap, the scoop bucket, and winget); v1.0.1 is a pre-release of the same
code rebuilt with Go 1.27.5. `main` carries the unreleased 1.1.0 work —
its next tag is the candidate 1.0.2: vault format v2 for new vaults (v1
frozen; both pinned by docs/test-vectors.json), the `git-remote-coffer`
helper (progress milestones, writer lock, `--atomic`/`--force-with-lease`,
server-side non-fast-forward protection, credential approval, upstream
auto-attach after fetch/push, HEAD fallback for non-main repositories),
the `gitcoffer` CLI (init, status, key add/remove/list with path-less
key-file slots, rekey, gc with --prune and --repack, fsck, doctor,
check, move, migrate, backoff, export-bundle, version --json,
completion, self-describing `help`, per-slot `-kdf` costs), CI on
Linux, Windows, and macOS plus a git 2.30 floor leg, independent
agent-run security review rounds complete, a release workflow (six
platforms) and packaging manifests under `packaging/`, and the user
guide. docs/development.md tracks the work plan and the release gate.

## Iron Rule — English only

> Every artifact produced in this repository — code, comments, documentation,
> commit messages, issues, pull request descriptions, and release notes —
> must be written entirely in English. No exceptions, no mixed language.

## Routing

| Need | Read |
|---|---|
| Design rationale, components, protocol flows | docs/architecture.md |
| On-disk format (normative) | docs/format-spec.md |
| Security boundaries | docs/threat-model.md |
| Phases, testing strategy, conventions | docs/development.md |
| Contribution rules, commit style | CONTRIBUTING.md |

## Working rules for agents

- Build against the format specification, not against another
  implementation's behavior; if they conflict, the spec wins and an issue
  should be filed.
- Never commit real names, personal paths, machine-specific details, or
  narrative background. Examples use generic paths (`/mnt/usb/…`,
  `D:\backups\…`).
- Follow Conventional Commits; one logical change per commit.
- Both binaries exit 0 when started with no arguments: `gitcoffer`
  prints the command list, `git-remote-coffer` a note on what it is.
  winget's validation starts each installed command bare and routes a
  non-zero exit to a human reviewer, so keep that behavior in the two
  entry points (the e2e suite pins it).
- Do not renumber or move docs/ files; link by relative path.
- Build and test: `gofmt -l ./cmd ./internal` empty, `go build ./...`,
  `go vet ./...`, `go test ./...`. The e2e package drives real git and
  builds the binaries itself; git must be on PATH. Fault injection uses
  the COFFER_CRASH environment variable (internal/vault crash points).
