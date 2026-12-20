# Changelog

## Unreleased

- CLI: `gitcoffer help` (also `-h`/`--help`, and `gitcoffer help
  <command>`) now prints a self-describing guide — what the tool is, the
  `coffer::` URL form, every command with its arguments and behavior,
  how passphrase prompts behave under a non-terminal stdin, and the
  exit codes — so a person or a program can operate the CLI without
  opening the documentation. Usage errors exit 2 — unknown commands,
  wrong argument counts, and bad flags alike — and per-command usage
  lines point at the matching help section; `-h` on a subcommand exits
  0 instead of reporting a flag error.
- CLI: `gitcoffer check <vault-directory>` — the three-state probe from
  the 1.1.0 plan, in the style of git-remote-gcrypt's --check: exit 0
  the vault opens with the passphrase, 1 the path holds a vault that
  does not open (wrong passphrase or damage), 100 not a vault or
  unreachable. Serving an older manifest generation prints a warning
  but still exits 0 — a recoverable vault must not read as missing. The
  user guide's Maintenance section gained the scheduling recipe: cron
  and Task Scheduler lines that feed the passphrase from a
  permission-protected file, with the honest note about what that file
  grants.
- Helper: upstream auto-attach, from a real v1.0.0 report (after
  re-pointing `origin` from a host to a vault, `git pull` silently did
  nothing and VSCode showed "Publish Branch" — no upstream tracking
  after the switch). After a push, or after a fetch that transfers
  something, when the caller's current branch tracks nothing anywhere and
  the coffer remote has a branch of the same name, the helper attaches
  it (`main` -> `origin/main`) and prints what it did plus the undo
  (`git branch --unset-upstream`). Guards, each with a reason: current
  branch only, and the batch must have been exactly that branch — the
  closest available proxy for intent, since git does not tell the helper
  whether the push was `--all`/`--mirror` (a single-ref `--all` push
  looks identical to a plain one, and then the branch just pushed is
  attached while it is the current branch, with the undo printed);
  never when any upstream is configured, so the documented
  host-plus-vault dual-remote flow keeps its tracking; never under a dry
  run; non-bare callers only; a clone mid-fetch is left to git's own
  tracking setup. When a guard blocks an otherwise-eligible attach, the
  helper prints the `git branch --set-upstream-to` hint instead of
  acting. The README's "pull does nothing" section and the guide's
  troubleshooting row now lead with the automatic fix.
- CLI: `gitcoffer move <vault-directory> <new-path>` — relocate a vault
  directory, from the 1.1.0 plan. The source is never modified, so the
  worst outcome is a cleaned-up partial target. Refusals: source not a
  vault or actively locked; target non-empty, an existing vault, or
  inside the source. Same-filesystem moves are one atomic rename;
  cross-filesystem moves copy under the source's writer lock and the
  copy is opened and fscked before success is reported (the copy is
  fsynced first, the writer lock file never travels, and both the
  rename and the source-removal answer re-check that no writer has
  appeared in between), then the
  command asks whether to remove the source (declining, or a
  non-interactive run, keeps it as the natural backup). The report
  prints the exact `git remote set-url` line, flags key-file slots
  whose recorded path the move invalidates (accurately for slots that
  carry a content hash and for pre-recognition slots), and cautions —
  best effort, by filesystem type; some cloud-sync folders report as
  ordinary local disks and are not detected — when the target sits on
  an online or synced layer. The guide's
  Maintenance section documents the whole flow, including the key-file
  caveat.
- Format v2: the manifest AAD additionally binds the generation number
  ("coffer/2/manifest/<id>/<generation>"), so refiling an older
  manifest's ciphertext under a newer generation's name now fails
  authentication — rollback becomes a rejection instead of a fsck-time
  warning. Structures and slot crypto are unchanged from v1; a v2
  manifest read tolerates v1-sealed generations so an interrupted
  migration stays readable (meta flips to v2 first, then each
  generation is resealed; the prev chain hashes the plaintext, so
  resealing leaves it intact). New vaults are created on v2. 1.0.0
  binaries refuse a v2 vault at vault.meta with the explicit
  unsupported-version error — the one-way door the migration command
  states before acting. While the migration is running, a v2 vault
  accepts v1-sealed manifests (the fallback that keeps an interrupted
  migration readable); when the migration completes, meta records
  `manifest_seal: 2`, which closes that window — from then on a
  v1-sealed manifest is damage, so a pre-migration manifest copy
  (an attacker's earlier image of the medium) re-filed under a fresh
  generation fails authentication. The marker is plaintext meta, not
  itself authenticated: editing it reopens the window, but a
  medium-writer retains plain truncation either way (spec §9, threat
  model). The grammar leaves room for the recorded
  format-v2 candidates (unknown slot input types and manifest fields
  are skipped by this build's reader) so public-key slots can land
  without a v3.
- Platform probes: on Linux the filesystem-name probe now resolves the
  type from /proc/self/mountinfo (statfs only yields magic numbers, so
  every FUSE/network filesystem — sshfs, rclone, NFS, CIFS — read as
  "unknown"), which lets doctor report real types and makes move's
  sync-layer caution fire on network and sync mounts (its list gains
  sshfs, 9p, Ceph, Gluster, and generic FUSE). Passphrase prompts are
  now silent when stdin is not a terminal — a scheduled run's passing
  output is just its summary line, so a cron log or mail stays readable
  (and the guide's schedule recipes no longer need `>/dev/null`);
  a failed prompt read says so explicitly instead of surfacing a bare
  EOF.
- CLI: `gitcoffer migrate [-yes] <vault-directory>` — the explicit,
  in-place v1→v2 conversion: fsck must pass first, the writer lock is
  held throughout, only meta and manifests are rewritten with the same
  write-temp-and-rename atomicity rekey uses, the result is reopened
  and fscked before success is reported, and an interrupted run —
  even one cut off right after the meta flip — is finished by running
  it again. Confirmation is required (or `-yes`
  for scripts); `status` and `doctor` print an upgrade hint on v1
  vaults. Conformance vectors pin the v2 manifest seal.
- Key files: migratable paths via content recognition. A key-file slot
  now records what its key file hashes to (`keyfile_id`, an optional
  field in the same version-free class as `input`/`keyfile`, so 1.0.0
  readers simply ignore it). When the recorded path no longer exists —
  the vault-plus-key-file set moved between machines or drive letters —
  the file is recognized by content through a shallow, bounded search of
  the folder holding the vault and the vault directory itself. A file
  whose content changed at the recorded path is refused with a precise
  error instead of a generic authentication failure. `rekey` refreshes
  the recorded hash; `doctor` reports a recognized key file; `move`'s
  key-file notes mention recognition.
  The threat model states the honest trade: the hash is plaintext in
  vault.meta, letting an attacker verify key-file candidates without
  the Argon2id cost — random key files (what Coffer creates) are
  unaffected.
- CLI: `gitcoffer gc --repack` — reclaims deleted history for real, the
  1.1.0 plan's repacking item. Plain gc works at file granularity, so an
  object file written by a push that also carried a since-deleted branch
  stays referenced as long as any object in it is reachable. The repack
  decrypts every object file into a scratch repository, has git rebuild
  one pack from the current refs' closure, stores it and commits a new
  manifest generation (same refs, exactly one pack), then — still under
  the writer lock — removes every older generation and the packs only
  they referenced. Objects under deleted refs physically leave the
  medium; the recovery generations are dropped with them (space traded
  for the fallback window, deliberately). Crash-safe throughout
  (objects before manifest, removals after the commit, lock re-verified
  before the destructive tail, concurrent pushes detected and refused
  mid-flight); an interrupted repack leaves a vault that opens, with
  leftovers the next gc — or a re-run of the repack — sweeps. The
  on-disk format is unchanged — v1
  vaults stay v1, v2 stay v2 — and the guide/threat-model wording about
  deleted history now points at the command instead of a future
  feature.
- Brute-force resistance options, honestly scoped per the 1.1.0 plan:
  guessing a vault's passphrase is an offline attack, so the real
  defenses are passphrase entropy and per-guess cost. (a) `key add` and
  `rekey` accept `-kdf m=<KiB>,t=<iterations>,p=<lanes>` (subset
  allowed, defaults m=65536,t=3,p=4, validated against the existing
  ceilings) — each Argon2id pass is the price of every guess against
  that slot, forever; a choice below the recommended default prints a
  note so the flag is never mistaken for hardening in the wrong
  direction. (b) `gitcoffer backoff on|off <vault>` opts a vault into
  the interactive-attempt backoff: gitcoffer's own prompts re-ask with
  a progressive delay (1s, 4s) after wrong passphrases — terminals
  only, scripts and pipes keep the single classic attempt; only
  authentication failures retry. Toggling requires the current
  passphrase (the setting lives in vault.meta as an optional field
  older binaries ignore). Documented as anti-casual, not
  anti-attacker; no lockout, no self-destruct. `key list` shows the
  state.
- Privacy policy: PRIVACY.md now covers what the 1.1.0 candidates add —
  the tracking
  setting the helper writes into the working repository, the key-file
  content search next to the vault, the three new header fields, and
  the copy `gitcoffer move` writes across disks.
- development.md: the 1.1.0 work plan's status now says the work lives
  on `main` (cherry-picked from the former `develop` branch) and lists
  every plan item as implemented.
- CLI: running `gitcoffer` with no arguments now prints the command
  list on stdout and exits 0 (it printed the usage on stderr and exited
  2), and `git-remote-coffer`, started with no arguments, prints a note
  on what it is and exits 0 (it exited 128). Reason: package validators
  start each installed command with no arguments and route any
  non-zero exit to a human reviewer — winget's pipeline flagged exactly
  these two runs on the 1.0.0 submission, so every winget update would
  need the same manual review. Usage errors with arguments — unknown
  command, missing subcommand, wrong argument count, bad flag — still
  exit 2, and `key` without a subcommand now says what is missing.
- CLI: `gitcoffer version` prints a second line naming the Go toolchain
  the binary was built with and linking its exact source (the tag for a
  release, the commit for a repository build), with the invitation to
  download it and build the program yourself; `--json` carries the same
  facts as `go_version` and `source`. The installers report the version
  line only.
- Key files: slots without a path in the header — the 1.1.0 plan's
  last open item. `key add -keyfile` records only what the key file
  hashes to (`keyfile_id`), never its path, so vault.meta no longer
  carries text that can reveal a username or where the second factor
  lives. The file is located by content in a fixed order:
  `COFFER_KEYFILE`, a new environment variable naming a key file
  explicitly — the way to keep the file away from the vault, the
  stronger setup — then the bounded search of the folder holding the
  vault and the vault folder. `key add` says when a file outside those
  folders makes the variable necessary; `key list` describes path-less
  slots; `doctor` reports where each key file comes from or that it is
  missing; `move` flags a key file sitting in the folder being left
  behind. Slots made by earlier versions keep their recorded path and
  open from it exactly as before (a rekey on them refreshes the hash
  only). Binaries before 1.0.2 cannot use a path-less slot — the
  vault's other slots still open it there. Spec §3, the threat model,
  and PRIVACY.md state the new shape; a key file kept next to the
  vault sits on the same medium as the ciphertext, which the guide and
  the threat model now say plainly.
- Docs brought in line with the repository: the one-way door of format
  v2 names the binaries it concerns (1.0.0 and 1.0.1) where help, the
  status and doctor hints, the migrate prompt, and the guides said
  "older than 1.1.0"; SECURITY.md's supported-versions section
  describes release candidates as they are versioned now and says that
  new vaults use format v2; development.md, AGENTS.md, the guide's CLI
  table, and the support matrix reflect the current command surface,
  repository layout, and release facts. CI gains a gofmt step, so the
  gofmt-clean convention is enforced rather than assumed.
- Documentation and help consistency round (agent-audited): the
  non-fast-forward row no longer claims `gc --prune` erases overwritten
  commits (only `--repack` does); the Task Scheduler recipe ends with
  `exit $LASTEXITCODE`, because PowerShell's `-Command` otherwise
  reports only 0 or 1 and the 100 state never reaches Last Run Result;
  the help EXIT CODES list gains check's 100; `version`'s usage error
  gains the hint every other command prints; the PowerShell completion
  no longer offers `--keyfile` for `rekey`; the format spec documents
  the `backoff` header field, names every meta rewriter, and fixes the
  identifier sentence (slot ids are integers); guard tests now pin the
  documented flags and the documented `gitcoffer version` output
  against a release-stamped build; the key-file search bound reads
  "per directory"; PRIVACY.md lists all three temp prefixes and says
  "two" facts where it listed two; the gcrypt acknowledgment link
  points at the document that carries it; choosing-an-approach no
  longer overstates "no plaintext copy is ever written"; the README's
  tested section names what CI runs per leg and no longer implies all
  candidate archives are still downloadable.

## 1.0.1 (2026-12-20)

- A pre-release: the 1.0.0 product code unchanged — no Go source
  differs from v1.0.0 — rebuilt with Go 1.27.5, plus the documentation
  on this list. Vaults need nothing: 1.0.1 opens every 1.0.0 vault,
  and 1.0.0 opens what 1.0.1 creates.
- winget: merged and published on 2026-12-17
  (microsoft/winget-pkgs#450948). The install sections in the README
  and the guide now give `winget install Ziqing7226.GitCoffer` as a
  live command; AGENTS, `packaging/README.md`, and the store gate in
  development.md are updated to match.
- Docs wording: the README intro and the guide's clone paragraph no
  longer say the repository comes back from the vault "alone" — with
  a key-file slot the passphrase alone does not open the vault; the
  wording now matches the store description's "with the configured
  credentials".
- development.md: the maintainer added a 1.1.0 feature — key-file
  slots record only the content id (`keyfile_id`), never a path, so
  the header no longer carries text that can reveal a username;
  existing slots keep opening unchanged.
- Toolchain: Go 1.27.5 — encoding/json builds many error values from a
  crafted small input (GO-2026-7038 / CVE-2026-97050, a DoS-class
  flaw) and sits on the vault-header and manifest parse paths; the
  standard library fixed it in 1.27.5. The same line also carries the
  crypto/x509 deny-list for the compromised eMudhra CA keys
  (CVE-2026-111943, fixed in 1.27.3) — no runtime effect for Coffer,
  whose code has no networking. The 1.0.0 release binaries predate
  both; this release builds with the patched toolchain.
- Privacy: PRIVACY.md — what the tool does with data: the plaintext
  vault header's exact contents, the transient lock file (hostname and
  process id), the plaintext temp files a push or repack keeps in the
  OS temporary directory, passphrase handling through git's credential
  system (with the helper-by-helper caching list, including the
  plaintext `store` caveat), key files, exports, and deletion;
  telemetry and processors: none, the code has no networking. Linked
  from the README; the winget PrivacyUrl points to it.
- winget manifest (the 1.0.0 store submission), per the reviewer's
  requests: Git.Git ≥ 2.30.0 declared as a package dependency; the
  description now says key-file slots also require the separately
  stored key file; PrivacyUrl added.
- Versioning convention: a.b.c with positive integers — a is the major
  direction, b the minor direction (its goals are written down before
  work starts), c the rc counter of the current direction; candidates
  (c > 0) ship as pre-releases, stables (c = 0) as full releases. The
  contract lives in CONTRIBUTING.md and the release workflow now marks
  c > 0 tags as pre-releases.
- README: a second screenshot set — "From GitHub to a vault", placed
  with the migration how-to — a single maximized-terminal session against a real
  GitHub-cloned repository (the session starts at git remote -v
  showing the GitHub origin): gitcoffer init, the set-url that moves
  origin to the vault, a push with the helper's own progress lines,
  then the vault on disk — a plain folder, and a file manager
  showing git.coffer among the drive's other folders. Captured with
  editor AI features disabled and an English locale.
- README: an "Inside VSCode" section shows the native-editor experience
  — publish, the passphrase prompt, in-sync state, and the built-in
  commit graph — as four screenshots taken against a real vault on a
  USB drive.
- development.md: the maintainer named the 1.1.0 work plan — a
  three-state vault check command, migratable key-file paths, gc
  repacking, and the format-v2 manifest-generation AAD binding — and
  declined the VSCode companion extension outright.
- Documentation consistency round: architecture's CLI list includes
  `completion`; the user guide documents the key-file registered-path
  model (exact path required, copies do not unlock, moving the vault or
  key file to another machine locks the slot); AGENTS states the tap
  and bucket are live (winget was still in review at that point; it
  merged on 2026-12-17); a stale troubleshooting row reworded.
- Documentation: the weakest-link scenario merged into "Choosing an
  approach"; "How Coffer is tested" now states plainly that the review
  rounds are agent-run (not a paid third-party audit) and that macOS
  coverage is CI plus specialist review with no hand-testing on Apple
  hardware; the install sections name the live Homebrew tap and scoop
  bucket (winget was still in review then); .gitignore gains coverage
  and log artifacts.

## 1.0.0 (2026-10-12)

- macOS review of the rc.3→rc.6 delta — all findings fixed: the
  key-file containment check compares directory identity along the
  recorded path, not just path spelling (on case-insensitive volumes —
  default APFS, exFAT/FAT media — a differently-cased path could
  previously place a second factor inside the vault it protects); the
  zsh completion loads compinit itself when the stock shell has not
  (the eval path previously printed "command not found: compdef" and
  activated nothing there); doctor's key-file presence probe reads the
  recorded path verbatim instead of its display-sanitized spelling;
  fsck no longer counts Finder metadata junk in obj/ as orphans.
- Windows: `gitcoffer doctor` now reports the filesystem (NTFS, exFAT,
  FAT32, ...) and warns on FAT media like on Linux and macOS — the
  filesystem line had never been implemented on Windows. rc.5's exFAT
  fix note was Linux-side only: the corrected statfs magic does not
  compile into Windows builds, and the note should have said so.
- macOS: GUI-app PATH guidance (Dock-launched VSCode does not see
  ~/.local/bin), Gatekeeper quarantine recovery for browser downloads,
  a zsh completion that activates via eval on the default shell, bash
  completion falls back to file names, exFAT no longer triggers the
  FAT32 size-cap warning, AppleDouble/.DS_Store files no longer count
  as object files, and object-file reads refuse planted symlinks and
  FIFOs like every other untrusted read.
- CLI shape finalized before 1.0.0: `gitcoffer gc` is report-only by
  default and deletion requires `--prune` (the `--dry-run` flag is
  gone — the default IS the dry run). `gitcoffer version --json`
  serves structured consumers, and `gitcoffer completion` emits
  scripts for bash, zsh, fish, and powershell. Installers
  (`scripts/install.sh`, `scripts/install.ps1`) download, verify, and
  install release binaries in one step.

- Reliability and cross-platform review round — all findings fixed:
  export-bundle resolves its output path against the caller's directory
  (a relative path previously vanished with the scratch repository);
  a vault can no longer be bricked by adding a 17th key slot or by a
  manifest growing past the 8 MiB read ceiling (both refuse honestly
  with the vault intact); force-with-lease performs its sanctioned
  non-fast-forward overwrites (`option cas`); rekeying a key-file slot
  preserves the second factor instead of silently downgrading it;
  a ref deleted and re-created in one push batch requires --force;
  passphrases containing control characters are refused at creation;
  dead-pid detection distinguishes reaped children (the initial
  EPERM-as-alive hardening broke Unix lock stealing); untrusted paths
  are sanitized before printing.
- exFAT detection fixed: the kernel statfs magic in doctor was wrong,
  so every real exFAT disk reported an unknown filesystem (found
  testing on real external drives).
- Final pre-1.0.0 security review (cold, full code) — all findings
  fixed: manifest reads are bounded and symlink-refusing like every
  other metadata read (a planted manifest.<n> symlink/FIFO/oversized
  file previously hung or OOM'd every operation); concurrent key
  operations re-read vault.meta under the lock so a rotation can no
  longer be silently undone by a stale snapshot; the helper surfaces
  fallback-to-older-generation instead of silently serving stale data
  (fetch and push warn on every operation, a later push quarantines the
  damaged generation so the vault recovers instead of locking forever,
  and the commit slot-occupied error distinguishes damage from
  concurrency); a planted
  obj symlink no longer redirects object writes into an arbitrary host
  directory.
- Windows: a crashed holder's vault.lock is now stolen immediately —
  pid liveness is probed via OpenProcess instead of waiting out the
  staleness window (the lock message's delete guidance remains as the
  last resort). Cross-system field testing confirmed every functional
  area on Windows; the remaining field-report items were verified fixed
  in rc.2 (the LFS warning lives in the git-remote-coffer binary and
  fires before the pre-push hook; gitcoffer status warns on fallback).
- Server-side non-fast-forward protection: a vault branch only moves to
  a descendant of its current tip unless the push is forced — unrelated
  or rewritten histories are refused with a remedy instead of silently
  overwriting the branch (the overwritten commits would be unrecoverable
  after gc). The LFS warning now fires before the pre-push hook, and
  `gitcoffer status` warns when the newest manifest generation is
  unreadable and an older one is being served.

- Cross-platform robustness gate passed: the full functional checklist
  ran twice independently on real Windows hardware and on Linux against
  the release-candidate binaries, including cross-system relay on one
  vault and three external-device batteries (exFAT, FAT32, ext4).
- doctor's temp-file scan covers the vault root (interrupted manifest
  writes), matching what gc sweeps — found in cross-platform field
  testing.
- Release trust chain: archives are built with the pinned toolchain
  (CGO disabled, trimpath), checksummed, the checksums signed keylessly
  (Sigstore OIDC via cosign — no stored secrets), an SBOM (spdx-json)
  attached, and GitHub build attestations recorded for every archive.
- CI hardening: race-detector and govulncheck legs, fuzz seeds for the
  untrusted-input parsers (vault.meta, manifest records, chunk framing),
  and a dedicated leg running the full suite against git 2.30 — the
  supported floor is now tested, not asserted.

- `gitcoffer export-bundle <vault> <file>` — the guaranteed exit path: a
  plain, stock-git-readable bundle of everything in the vault.
- `gitcoffer doctor <vault>` — environment and vault health check (git
  version, helper discoverability, meta shape, key-file presence,
  filesystem characteristics, leftover state).
- `gitcoffer gc` — report what would be reclaimed without deleting.
- Pushes from Git-LFS-configured repositories warn that LFS content is
  not part of the vault.
- Independent security review (three cold reviewers) — all confirmed
  findings fixed: unbounded reads of untrusted metadata, crafted
  `vault.meta` shapes, future-dated planted locks, sha256 and shallow
  caller guards, `--atomic` report contract, commit-race narrowing,
  locked meta rewrites, append-tamper detection, vector parameter
  pinning.
- Disk-full robustness suite (user-namespace tmpfs, free-space sweep).
- Security policy ([SECURITY.md](SECURITY.md)); support matrix
  ([docs/support-matrix.md](docs/support-matrix.md)).

## 1.0.0-pre

First pre-release: vault format v1 (frozen, pinned by
[docs/test-vectors.json](docs/test-vectors.json)), remote helper with
progress milestones, writer lock, `--atomic`/`--force-with-lease`,
credential approval, HEAD fallback for non-main repositories; full
`gitcoffer` CLI (init, status, key add/remove/list, rekey, gc, fsck,
version); security-reviewed; six-platform release binaries.
