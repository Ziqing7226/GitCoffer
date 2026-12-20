# Privacy policy

GitCoffer is a local tool: it stores an encrypted copy of a git
repository inside a folder — a *vault* — on a disk you choose. This
page describes what the software does with your data. It applies to the
binaries published under [Ziqing7226/GitCoffer](https://github.com/Ziqing7226/GitCoffer),
however you installed them.

## In one sentence

The tool makes no network connections, collects nothing, and keeps
everything on the disks you chose.

## What is stored, and where

- **Vault content.** Whatever you push into a vault — commits,
  branches, tags, file contents — is encrypted and written only to the
  vault directory. Your local working repository stays a normal git
  repository, plain and standard. The one thing Coffer writes into it
  is a tracking setting: after a fetch or push, when your current
  branch has no upstream and the vault holds a branch of the same
  name, Coffer makes the branch track the vault remote — the same two
  settings `git branch --set-upstream-to` writes — and prints the
  command that undoes it. (A fetch stores the commits and branches it
  fetched into the repository, as it does from any remote.)
- **Vault header.** One small file inside the vault (`vault.meta`) is
  intentionally not encrypted: without it, the vault could not ask
  for your passphrase. It stores a random vault id, the creation time,
  the key-slot parameters (the Argon2id cost settings, their salts, and
  the wrapped, encrypted key material), and — for key-file slots — a
  SHA-256 digest of the key file's bytes, used to find the file when
  the vault opens. (Key-file slots added by versions before 1.0.2
  also hold the path the key file had back then.) Two more facts
  live in it: whether the vault's interactive retry delay is switched
  on and which manifest sealing scheme the vault accepts (v1 or v2).
  It never contains your passphrase, the key file's content,
  repository data, branch names, or your file names.
- **Object files and the manifest.** Everything else in the vault is
  ciphertext: the packs of repository data sit under random file names,
  and the manifest — which lists the branch and tag names — is kept in
  numbered generations. Anyone holding the disk without the passphrase
  sees ciphertext, the header facts above, and the filesystem's own
  metadata (file count, approximate sizes).
- **Lock file.** While an operation has the vault open for writing, a
  small `vault.lock` file names the machine (its hostname) and the
  process id holding the lock. It exists only during the operation —
  after a crash it can remain, holding the same facts, until the next
  operation clears it. It contains nothing from the repository.
- **Nothing else.** The tool writes no configuration, cache, database,
  or log files. Three things are written outside the vault, each where
  you direct: an export bundle (see below); the key file itself, when
  `gitcoffer key add -keyfile <path>` finds no file at the path you
  give and creates one with random bytes; and — with `gitcoffer move`
  across disks — a copy of the whole vault, still encrypted, at the new
  location. Other than that tracking setting, Coffer makes no changes
  to a working repository.

## Temporary files

While a push or a repack runs, plaintext pack data and a scratch
repository are kept in the operating system's temporary directory
(names starting with `coffer-pack-`, `coffer-repo-`, or
`coffer-repack-`) and deleted
when the operation finishes. If an operation is killed mid-flight,
leftovers stay in the temp directory like any other temp file, until
the system's own cleanup removes them.

## The passphrase and credential caching

The passphrase is requested through git's own credential flow: a
terminal prompt (or VSCode's native input box), or — if you configured
one — your git credential helper.

After a successful push or pull, Coffer reports the passphrase as
valid to git (`git credential approve`), so a configured helper may
remember it. What happens then is decided by your git configuration:

- `cache` keeps it in memory for a timeout, then forgets it;
- Git Credential Manager, `wincred`, and `osxkeychain` store it in the
  operating system's credential store;
- the plain `store` helper writes it to an unencrypted file
  (`~/.git-credentials`) — do not use that helper if you do not want
  the passphrase on disk.

Coffer itself never writes the passphrase to any file, log, or
registry; it exists in process memory only while a command runs. The
exact approve and reject commands are in the
[user guide](docs/user-guide.md).

## Key files (optional second factor)

A key-file slot requires two secrets: the passphrase and the bytes of a
key file you keep somewhere else. The key file's content is fed into
the same key derivation as the passphrase; the file itself is never
copied into the vault. A slot you add today stores no path to the file
— only a digest of its bytes — so the vault header says neither where
the key file lives nor under which user name. To open the vault, the
tool finds the file by that digest: at the path you name in the
`COFFER_KEYFILE` environment variable, if you set it, and otherwise
among the regular files in the vault's own directory and in its parent
directory — a shallow, bounded look, at most 1,000 entries per
directory and 1 MiB per file. It never searches anywhere else. Slots added by versions
before 1.0.2 also store the path the key file had when the slot was
created, and those slots keep reading that path first. Losing the key
file makes the slot unopenable.

## Exports

`gitcoffer export-bundle` decrypts a vault into a standard git bundle
at a path you choose, on your machine. It is the escape hatch: plain
data exists only where you put it, for as long as you keep it.

## Deletion and uninstall

- **Vault.** Delete the vault directory and the data is gone: the tool
  keeps nothing elsewhere, and there is no server-side copy.
- **Program.** Uninstalling removes the binaries only. Vault
  directories are yours; they stay where they are.
- **Credentials.** A cached passphrase is removed with
  `git credential reject`, or through your helper's own settings.

## Telemetry and processors

None. The binaries make no outbound network connections — no
telemetry, no analytics, no crash reports, no update checks. No third
party processes your data: there is no service, no backend, and no
account. If you installed through a package manager (winget, Homebrew,
scoop), that manager's own telemetry — if any — is governed by its
policy, not by this project.

## Contact

Questions about this policy can be raised in the project's
[issue tracker](https://github.com/Ziqing7226/GitCoffer/issues).

Last updated: 2026-12-20.
