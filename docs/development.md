# Development Plan

Coffer's first deliverable is the specification (this repository's docs);
code follows in the phases below. Phase scope is fixed; dates are not.

## Stack

- **Language: Go.** Static single-binary cross-compilation (linux/amd64,
  linux/arm64, windows/amd64, windows/arm64, darwin/amd64,
  darwin/arm64), mature crypto
  in the standard library and
  `golang.org/x/crypto` (argon2, chacha20poly1305), and straightforward
  subprocess glue for git plumbing.
- **Dependencies stay minimal**: stdlib plus `golang.org/x/crypto` for the
  MVP; a CLI framework only if stdlib `flag` genuinely hurts.
- **git is the only runtime dependency** (unmodified). The helper shells out
  to git plumbing to move and inventory packs — `pack-objects --revs` to
  build packs in the caller repository on push, `index-pack --stdin` to
  import objects on fetch, `show-index` for inventory — rather than
  reimplementing pack handling.

## Repository layout

```text
cmd/gitcoffer/          lifecycle CLI (init, status, rekey, key, gc, fsck, doctor, check, move,
                        migrate, backoff, export-bundle, version, completion, help)
cmd/git-remote-coffer/  the remote helper
internal/proto/         git remote-helper protocol (stdio framing, capabilities)
internal/vault/         on-disk format per docs/format-spec.md
internal/crypto/        key slots, DEK/KEK envelope, chunked AEAD streams
internal/packproc/      git plumbing wrappers (index-pack, show-index)
internal/bundle/        export-bundle and gc --repack (scratch repositories, pack rebuilds)
internal/e2e/           golden protocol tests driving real git against the built binaries
docs/                   specifications and guides
packaging/              store manifests: Homebrew tap, scoop bucket, winget
scripts/                install.sh and install.ps1
```

## Phases

### Phase 0 — Spike (days)

Prove the risky unknowns with throwaway code.

- [x] Minimal `git-remote-coffer` shim: git discovers it on PATH, `list`
      works against a plaintext directory, a push round-trips locally
      (no crypto yet).
- [x] Passphrase prompt observed through `git credential fill` — terminal
      prompt and GIT_ASKPASS paths, on Linux.
- [x] The same prompt observed inside the VSCode UI, and on Windows and
      macOS — covered with stronger evidence later: the golden e2e suite
      drives the askpass path on all three CI operating systems, and the
      Phase 2 checklist records the by-hand VSCode pass (native input box,
      wrong passphrase, cancel).
- [x] Windows: helper discovery from VSCode's bundled git confirmed;
      binary stdio confirmed free of CRLF issues — delivered with
      stronger evidence in the 1.0.0 cycle: cross-system field testing
      on real Windows hardware covered VSCode publish flows and the
      CRLF handling end to end (the credential parser also trims a
      stray carriage return defensively).
- [x] Validation floor confirmed against a pinned git 2.30 build
      (container) — protocol behavior, not just compilation. Delivered
      late, in the 1.0.0 cycle: the `floor-git-230` CI leg builds
      git 2.30.0 from source and runs the full suite — and immediately
      caught the valueless option-probe incompatibility.

Exit criteria: a push initiated from VSCode reaches our code on every
supported operating system.

### Phase 1 — MVP (weeks)

- [x] Format v1 fully implemented: key slots, manifest, chunked object AEAD.
- [x] Helper capabilities: `list`, `fetch`, `push`, `option`,
      `object-format`.
- [x] `gitcoffer init` and `gitcoffer status`.
- [x] CI (GitHub Actions): unit tests plus golden protocol tests on
      ubuntu-latest, windows-latest, and macos-latest, driving real git
      clone/push/fetch against a vault.

Exit criteria: full clone → push → re-clone round-trip on every matrix
OS; `kill -9` at any write stage leaves a valid vault; a flipped byte in
any structure produces a precise error, never a panic. All three are
enforced by the e2e suite (`internal/e2e`); the Windows and macOS legs
run in CI.

### Phase 2 — Hardening

- [x] Progress reporting: `option progress` honored with stderr milestones
      on fetch and push — the channel git relays to terminals and the
      VSCode output panel.
- [x] Error messages that state what failed and what to do next.
- [x] Writer serialization: a transient `vault.lock` guards every write;
      concurrent writers queue instead of losing updates, and a crashed
      holder's lock is stolen once provably stale (format-spec §6).
- [x] `git push --atomic` and `--force-with-lease` honored end to end;
      the passphrase is approved to git after successful authentication,
      so configured credential helpers can remember it.
- [x] The insteadOf recipe documented (README, architecture notes).
- [x] Large-repository smoke test (10k commits) with timing budgets,
      opt-in via `COFFER_E2E_LARGE=1`; `COFFER_E2E_LARGE_DIR` places the
      vault on external media. Reference run on FAT32 USB media: full
      push 6.1s, fresh clone 3.4s, incremental push 3.5s, 4.9 MiB vault
      (budgets 10m / 10m / 2m). The whole e2e suite also passes with all
      vault data on FAT32 external media.
- [x] A VSCode validation pass in the UI — publishing a branch from the
      Source Control view prompts in a native input box; a wrong
      passphrase surfaces the actionable error including the eviction
      recipe; canceling the prompt reports the empty credential.
      Validated by hand in VSCode 1.140 on Linux.

### Phase 3 — Key management

- [x] Multiple key slots; `gitcoffer rekey` rewrites only `vault.meta` —
      tests assert object files stay byte-identical.
- [x] Optional key file as a second factor: the slot derives from
      passphrase + key-file bytes and records the path, so the helper
      reads it automatically (no per-remote configuration). That was
      the 1.0.0 shape; the 1.1.0 work plan below takes the path out of
      the header.
- [x] `gitcoffer gc` (orphaned objects, `.tmp` sweep, generation pruning;
      holds the writer lock across scan and sweep; refuses to delete
      anything if any generation fails to decrypt) and `gitcoffer fsck`
      (slot shapes, manifest authentication, `prev` chain, ref inventory,
      per-object AEAD + checksum + size; first divergence per structure).

### Phase 4 — v1.0

- [x] Release binaries: a tag-driven release workflow builds six targets
      (linux/amd64+arm64, windows/amd64+arm64, darwin/amd64+arm64) with
      checksums and publishes the GitHub release; scoop, winget, and
      Homebrew manifests are prepared under `packaging/` and submitted
      with the stable 1.0.0 (all three stores are live).
- [x] User guide pages — [user-guide.md](user-guide.md): install,
      quickstart, keys and recovery, maintenance, troubleshooting; the
      README carries the quick start and a CLI reference.
- [x] Security review of the crypto envelope and error paths; format v1
      frozen as stable. A self-review covered the KDF/AEAD envelope, AAD
      bindings and nonce bounds, error and credential paths (passphrases
      never cross argv or logs), the filesystem attack surface, and every
      recovery path; an independent review followed — three cold reviewers
      with no prior context (cryptography, Go application security, git
      protocol and backup integrity) auditing from the repository alone.
      Their confirmed findings are fixed with regression tests: unbounded
      reads of untrusted metadata paths (a planted key-file path or lock
      symlink aimed at /dev/zero would read forever), crafted vault.meta
      shapes (non-hex ids enabling paste-injection hints, slot floods,
      oversized headers), future-dated planted locks blocking writes past
      their stated date, undetected append-tampering of object files, and
      test vectors not pinning the Argon2id parameters — plus three from
      the protocol reviewer: pushing from a sha256 repository stored
      history the vault could never serve back (now refused in both
      directions), pushing from a shallow clone silently stored truncated
      history and poisoned later incremental pushes (now refused with an
      unshallow remedy), and an --atomic batch with a failed ref reported
      the other refs as ok without committing anything (the whole batch
      now reports error); a commit-time generation-exists check narrows
      the stolen-lock race window, meta rewrites take the writer lock and
      use unpredictable temp names, and the scratch environment also drops
      GIT_COMMON_DIR. One confirmed vulnerability fixed: predictable temp-file names
      let an attacker with brief write access to the medium plant symlinks
      turning the next write into an arbitrary-file replacement on the
      host — now refused via O_NOFOLLOW, regression-tested. Conformance
      test vectors published (docs/test-vectors.json) and re-verified on
      every test run.
- [x] Disk-full robustness: `TestDiskFullRobustness` (opt-in,
      `COFFER_E2E_FULL=1`) re-executes itself inside an unprivileged user
      namespace with a 1 MiB tmpfs as the vault medium and sweeps the free
      space upward. Observed: ENOSPC refusing pushes at three different
      layers (lock file, mid-object, mid-manifest), every refusal leaving
      the one-consistent-state invariant intact, a failed rekey leaving
      the old passphrase working, and full recovery once space returns
      (push, gc, fsck clean, byte-matching clone). No root or real disk
      needed; a FAT loop-device variant would need privileges and is
      optional.

## Toward 1.0.0 (gated work plan)

The stable tag must be mature enough to earn trust, so every maturity
item lands BEFORE 1.0.0 and the release candidate gates on real
dual-platform testing. The flow: finish the maturity batch, cut rc.2,
run the full checklist on real Windows hardware and Linux, and only
then cut 1.0.0.

**Done:**

- [x] Independent security review — three cold reviewers (cryptography,
      Go application security, git protocol and backup integrity); all
      confirmed findings fixed with regression tests.
- [x] Disk-full robustness — user-namespace tmpfs suite.
- [x] Release trust chain live on published assets: keyless Sigstore
      signature, SBOM (spdx-json), build attestations, checksums; the
      linux-amd64 archive and its checksum verified end to end with
      cosign.
- [x] Security policy, export-bundle, doctor, LFS warning, support
      matrix, "What Coffer is not", changelog.
- [x] Golden vault fixture, corruption matrix expansion, CI hardening
      (`go test -race`, govulncheck, git 2.30 floor leg, fuzz seeds).
- [x] Server-side non-fast-forward protection (from the Windows field
      report — the data-loss risk).
- [x] A macOS platform-expert audit (no Mac test device; expert
      analysis substitutes for hands-on testing) — every darwin path
      verified correct; findings were UX/hardening polish, all fixed:
      GUI-app PATH guidance, Gatekeeper quarantine recovery, a zsh
      completion that activates via eval on the stock shell, bash
      filename fallback, exFAT warning accuracy, AppleDouble counting,
      and bounded object-file reads.
- [x] GitCoffer rename and branch hygiene: all merged working branches
      deleted; main is the line of development.
- [x] v1.0.0-rc.1 published and verified end to end.

**The 1.0.0 maturity batch (lands before rc.2):**

- [x] `gitcoffer version --json` for structured consumers.
- [x] gc CLI finalized: report-only by default, real deletion requires
      `--prune` (the 1.0.0 window is the last chance to settle the CLI
      shape).
- [x] Shell completions (bash, zsh, fish, powershell) via
      `gitcoffer completion <shell>`, guard-tested against the command
      surface.
- [x] install.sh / install.ps1 that verify checksums against the
      published checksums.txt (install.sh verified end to end against
      the rc.1 release).
- [x] A final cold security review over the complete 1.0.0 code — the
      earlier round predates export-bundle, doctor, non-fast-forward
      protection, and the gc shape. Verdict: ready with fixes; all four
      findings (unbounded manifest reads, stale-snapshot meta rewrites,
      helper silence on fallback generations, obj-symlink write-through)
      are fixed with regression tests.

**The gate:**

- [x] v1.0.0-rc.2 published — as were rc.3 through rc.7 (the
      releases page now lists rc.6 and rc.7 of them).
- [x] Dual-platform robustness pass: the full functional checklist ran
      twice independently on real Windows hardware (and on Linux), all
      functional areas green; the field report's findings are fixed or
      verified in the current build.
- [x] Stable 1.0.0 — rc.7's code unchanged (the tag adds one
      documentation-only commit), after the dual-platform device gate
      closed (Windows full battery green two rounds per rc; Linux
      official-binary triple-disk matrix green).
- [x] Store submissions with real hashes — the Homebrew tap and the
      scoop bucket went live with 1.0.0; winget merged on 2026-12-17
      (microsoft/winget-pkgs#450948).

Deliberately deferred past 1.0.0 — recorded so the deferral is a
decision, not an omission. All three were taken up by the 1.1.0 work
plan below and are implemented on `main`:

- **gc repacking.** Every push writes one object file holding only the
  new objects, and the manifest carries the full inventory forward —
  manifest size and clone time grow with push count. Repacking
  consolidates object files behind the same crash-safe ordering. It is
  a data-path optimization and is safer with real-world data
  accumulated. — Implemented as `gc --repack`.
- **Binding the manifest generation into the AAD (format v2).** A
  medium-holder who kept an old manifest file can re-file it under a
  higher generation (rollback); fsck's chain check exposes this, but
  authentication itself rejects it once the generation is part of the
  AAD. That is a format change, so v1 stays as it is. — Implemented as
  format v2 with the explicit `migrate`.
- **Migratable key-file paths.** A key-file slot records the key file's
  exact path; recognizing the file by content instead lets a vault
  survive moves between machines and drive letters. — Implemented as
  content recognition, and the path itself is gone from new slots.

## The 1.1.0 work plan (named by the maintainer, 2026-10-12)

Status (2026-12-20): the 1.1.0 work lives on `main`, cherry-picked
from the former `develop` branch. Implemented: check, upstream
auto-attach, move, format v2 with the explicit migrate, migratable
key-file paths (content recognition), gc repacking (`--repack`), the
brute-force options (`-kdf`, interactive backoff), and key-file slots
without a path in the header (added to the plan on 2026-12-14; done on
`main`, with `COFFER_KEYFILE` as the explicit pointer).
The compatibility rule below holds throughout: v1 vaults stay v1 unless
explicitly migrated, and nothing changes without the user acting. The
work awaits the release gate (a candidate tag, dual-OS device testing)
before 1.1.0.

**Compatibility rule: upgrading to a 1.1.0 candidate (1.0.2 and
later) must not change existing vaults.** The check command is read-only; move relocates a vault
without touching its contents; key-file and repack changes
apply only when the user acts on a vault; format v2 exists only for
new vaults or an explicit, per-vault migration — and a 1.0.0 binary
refuses a v2 vault with the honest newer-version error rather than
damaging anything.

- **Vault check command** — a three-state probe in the style of
  git-remote-gcrypt's `--check`: exit 0 = vault exists and opens with
  the supplied passphrase; 1 = it is a vault but does not open (wrong
  passphrase or damage); 100 = not a vault (or unreachable). For
  backup scripts and tooling to branch on. Ship it with a copy-paste
  scheduling recipe in the guide — a cron line, and the Task Scheduler
  equivalent — so periodic health checks exist without a daemon.
  (2026-10-14)
- **Migratable key-file paths** (above).
- **Key-file slots: no path in the header** (maintainer decision,
  2026-12-14). The plaintext vault header records a second-factor
  slot's key-file path — text that can reveal a username and hints at
  where the second factor lives. New key-file slots record only the
  content id (`keyfile_id`, the SHA-256 of the file's bytes), and
  opening recognizes the file by content — the search the
  migratable-paths item introduced (the vault directory and its
  parent). Slots recorded by earlier versions keep opening exactly as
  before, so the compatibility rule above holds; the change is in
  what `key add`/`rekey` record and what the open path accepts, not
  in the format. The guide's registered-path section, the move
  command's key-file notes, and the status/doctor output need
  rewording to match; the fallback when no matching file sits near
  the vault (error text, and whether an environment variable may
  point at one) is decided during implementation.
  Implemented 2026-12-20: the lookup order is the recorded path (for
  slots that have one), then `COFFER_KEYFILE` — the environment
  variable, kept because a key file away from the vault is the setup
  that makes the second factor real against a stolen drive — then the
  content search. A slot added since cannot be used by binaries before
  1.0.2 (they see no path); the vault's other slots still open it.
- **gc repacking** (above) — reclaims deleted history for real.
- **Vault move command** — `gitcoffer move <vault> <new-path>` relocates
  a vault directory and nothing more: GitHub↔vault relocations stay the
  documented project-migration steps (plain git), and cloud targets are
  ordinary mounted paths. During the move the source is never modified,
  so the worst outcome is a cleaned-up partial target. Refusals: source
  not a vault or actively locked; target non-empty, an existing vault,
  or inside the source. Same-filesystem moves rename atomically;
  cross-filesystem moves copy and verify (open + fsck) before reporting
  success. The report prints the exact `git remote set-url` line for
  existing clones, flags key-file slots whose registered path the move
  invalidates, and warns when the target sits on a sync-client folder
  (detected through the doctor fsname probe). After a successful copy
  the command asks whether to remove the source vault; declining — or
  a non-interactive run — keeps it as the natural backup. (2026-10-13)
- **Manifest generation bound into the AAD (format v2)** (above) —
  turns rollback detection into rollback rejection, with a v1→v2
  compatibility story.
- **Explicit v1→v2 migration, in place** — `gitcoffer migrate <vault>`
  converts the vault to format v2 inside the same directory: fsck must
  pass first, the writer lock is held throughout, only meta and
  manifests are rewritten (v2 leaves packs unchanged) with the same
  write-temp-and-rename atomicity rekey already uses, and the migrated
  vault is reopened and verified before success is reported; an
  interrupted run is resumed by running the command again. In place
  means no doubled disk usage, no URL changes for clones, and no
  leftover old vault to dispose of. The command warns about the one-way
  door — older binaries refuse the migrated vault — before it acts.
  `status` and `doctor` surface an available migration as a hint line;
  nothing ever upgrades automatically. (2026-10-13)
- **Public-key slots (format v2 candidate).** Collaboration today has
  three gaps: granting a slot transports a secret (the new passphrase
  must reach the collaborator over a secure channel), there is no
  writer identity (a manifest proves *some* valid credential wrote it,
  not whose), and there are no hardware tokens. GPG was considered and
  declined: it would trade away the zero-dependency binary, the
  Windows experience, the frozen-format test vectors, and the
  tunable Argon2id cost model to gain gcrypt's strongest feature — and
  gcrypt already serves the people who want exactly that. The
  candidate instead: a new slot type sealed to a public key (X25519 +
  HKDF + XChaCha20-Poly1305 wrapping the existing DEK, the `age`
  pattern) — `gitcoffer keygen`, the public key travels over any
  channel, `key add --pubkey` grants access; per-writer identity
  wrapping rides the same redesign. Not 1.1.0 scope: to be added to
  v2 through its ignore rules (spec §9) when collaboration demands it —
  AAD binding has landed; writer identity and public-key slots have
  not. (2026-10-14)
- **Brute-force resistance options, honestly scoped.** Guessing a
  vault's passphrase is an OFFLINE attack: the attacker with the medium
  runs their own tools against the sealed key slot, so no rate limiter
  or lockout counter we ship can bind them — and a counter stored on
  the medium can simply be rewound. The real defenses are per-guess
  cost and passphrase entropy. Accordingly, two opt-in strengthenings:
  (a) per-slot KDF cost selection at `key add`/`rekey` (within the
  existing 1 GiB / t≤64 ceilings) — each Argon2id pass is the price of
  every guess, forever; (b) an opt-in interactive-attempt backoff in
  the CLI (progressive delay after failures), which by construction
  only affects someone using GitCoffer itself — documented as anti-
  casual, not anti-attacker. Toggling the backoff requires opening the
  vault with the current passphrase, as the maintainer specified. No
  lockout or self-destruct mechanisms: availability is not traded for
  security theater.
- **Upstream auto-attach on the coffer remote** (from a
  real-world v1.0.0 report: after re-pointing `origin` from GitHub to a
  vault, `git pull` silently did nothing and VSCode showed "Publish
  Branch" — no upstream tracking after the switch). After a fetch or
  push, when the caller's current branch has no upstream anywhere and
  the coffer remote has a branch of the same name, the helper attaches
  it directly (`main` → `origin/main`) and prints what it did plus the
  undo (`git branch --unset-upstream`). Guards, each with a reason:
  current branch only, and the push batch must have been exactly that
  branch — git does not tell the helper whether a push was
  `--all`/`--mirror`, so a single-branch `--all` push is indistinguishable
  from a plain one and is attached too, with the undo printed; a
  multi-branch batch never fires; no existing upstream anywhere —
  never steal tracking from another remote, which would silently
  repoint a later plain `git pull` in the documented GitHub-plus-vault
  dual-remote flow; exact name match; non-bare callers only; skip on
  dry runs. When a guard fails, print the hint line without acting.
  (Planned 2026-10-14; implemented with the rest of the plan.)

Deliberately declined: per-run CI performance budgets as failures
(flaky), a formal ADR directory (decisions live in the spec and
architecture notes), a comparison page (replaced by the neutral
"Choosing an approach"), and a VSCode companion extension (the CLI
already makes VSCode's Sync button work natively; 2026-10-12).

## Testing strategy

- **Golden protocol tests** drive real `git` end-to-end: create a scratch
  repository, add the coffer remote, push, clone elsewhere, compare. These
  are the highest-value tests in the project.
- **Fault injection**: a test hook aborts the helper at each named write
  stage; every abort point must leave a vault that opens and passes fsck.
- **Corruption matrix**: flip a byte in every structure type (meta slot,
  manifest, chunk header, chunk body, chunk tag) and assert the exact error.
- **Crypto conformance**: fixed test vectors for the key-slot envelope and
  chunk framing, published with the reference implementation.
- **Media validation**: the e2e suite passes with `TMPDIR` on FAT32
  external media (`GOTMPDIR` keeps build artifacts on an executable
  filesystem); vaults and scratch repositories then exercise a
  permission-less, case-insensitive filesystem end to end.
- **Git version matrix**: the validation floor (git 2.30, the first release
  with the helper `object-format` capability) and current git, across all
  supported operating systems. The exact versions exercised per release are
  the ones in the CI run of the commit each tag points to — public,
  never asserted by hand.

## Versioning

The version scheme — three positive integers a.b.c, rc candidates as
pre-releases, stables as full releases, and what each field means — is
a contributor contract and lives in
[CONTRIBUTING.md](../CONTRIBUTING.md#versioning). The next stable under
it is 1.1.0; its minor-direction goals are the work plan above.

## Conventions

- All artifacts in English — see CONTRIBUTING.md; reviews treat it as a
  hard requirement.
- Conventional Commits (`docs:`, `feat:`, `fix:`, `test:`, `refactor:`).
- `gofmt` and `go vet` clean — both fail CI; no generated files
  committed.
- Specification changes go through a PR that bumps the relevant version
  field. The format specification is normative: code is reviewed against the
  spec, not against another implementation's behavior.
