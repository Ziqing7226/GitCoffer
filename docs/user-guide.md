# User Guide

Coffer turns a directory on an external or secondary disk into an encrypted
git remote. `git push` works exactly as always; the bytes that reach the
disk are ciphertext. This guide covers installation, everyday use, key
management, recovery on a new machine, and maintenance.

## Requirements

- git ≥ 2.30 on `PATH`
- The two GitCoffer binaries, `git-remote-coffer` and `gitcoffer`, on `PATH`
  (git discovers the helper through `PATH`)
- A vault on a *different physical disk* than your working copy — that is
  the point: one disk failure must not destroy both

## Install

**Download a release** (Linux, Windows, macOS; amd64 and arm64) from the
[releases page](https://github.com/Ziqing7226/GitCoffer/releases), unpack, and
put both binaries on `PATH`. Verify — the second command proves git can
find the helper:

```console
$ gitcoffer version
gitcoffer v1.0.2
built with go1.27.5 — source: https://github.com/Ziqing7226/GitCoffer/tree/v1.0.2 (download it there to build gitcoffer yourself)
$ git-remote-coffer
git-remote-coffer is the GitCoffer remote helper: git starts it by itself for coffer::<vault-directory> URLs, so there is nothing to run by hand.
Manage vaults with the gitcoffer command — `gitcoffer help` explains every one.
```

Running `gitcoffer` with no arguments prints its command list and exits
0, like `-h`; only a mistyped command or flag is an error (exit 2). The
output above is what a 1.0.2 build prints; the 1.0.0 and 1.0.1 releases
print only the version line and treat a bare run as an error.

On Windows, the PowerShell installer
(`scripts/install.ps1`) does the same through `Invoke-WebRequest`.

**Or install with the script** (Linux/macOS): downloads the latest
stable release, verifies the checksum, and installs into `~/.local/bin`.
A pre-release is never picked on its own — set `GITCOFFER_VERSION` to a
tag to get one; the script header lists the options:

```console
$ curl -fsSL https://raw.githubusercontent.com/Ziqing7226/GitCoffer/main/scripts/install.sh | sh
```

**On macOS**, two platform specifics:

- **Terminal vs GUI apps.** VSCode launched from the Dock inherits
  launchd's minimal `PATH` (`/usr/bin:/bin:/usr/sbin:/sbin`) and will
  not find the binaries in `~/.local/bin` — pushes fail with
  helper-not-found while Terminal works. Fix either way: launch `code`
  from a terminal, run
  `launchctl setenv PATH "$PATH"` before starting VSCode, or install
  into `/usr/local/bin` (needs sudo once).
- **Gatekeeper.** Archives downloaded with a **browser** carry the
  `com.apple.quarantine` flag; first execution is blocked. Recover
  once: `xattr -d com.apple.quarantine <binary>` on both binaries, or
  allow via System Settings → Privacy & Security. The `curl`/`wget`
  installer path adds no quarantine.

The version output is self-describing. The first line is the version:
release archives print the release version, `go install …@vX` prints
that exact version, and a repository build reports the commit it was
built from. The second line names the Go toolchain the binary was built
with and links the exact source — the tag for a release, the commit for
a repository build — so building the same program yourself starts from
that download.

**Build from source** with Go ≥ 1.27. Either let Go fetch the source of
a tag for you:

```console
$ go install github.com/Ziqing7226/GitCoffer/cmd/gitcoffer@v1.0.2
$ go install github.com/Ziqing7226/GitCoffer/cmd/git-remote-coffer@v1.0.2
```


Substitute the tag of the release you want — `latest` resolves to the
newest stable release; the examples use the 1.0.2 candidate.

or download the source an archive's version line links and build it in
place (Go fetches the dependency modules on the first build):

```console
$ curl -fsSL -o GitCoffer.tar.gz https://github.com/Ziqing7226/GitCoffer/archive/refs/tags/v1.0.2.tar.gz
$ tar -xzf GitCoffer.tar.gz && cd GitCoffer-1.0.2
$ go build -o ~/.local/bin/ ./cmd/gitcoffer ./cmd/git-remote-coffer
```

**Package managers.** Homebrew tap (macOS / Linux):
`brew tap Ziqing7226/gitcoffer` then
`brew install Ziqing7226/gitcoffer/gitcoffer`. scoop (Windows):
`scoop bucket add ziqing7226 https://github.com/Ziqing7226/scoop-bucket`
then `scoop install gitcoffer`. winget (Windows):
`winget install Ziqing7226.GitCoffer`.

**Windows note:** add the install directory to `PATH` via system settings;
no administrator rights are needed anywhere.

**Shell completion.** `gitcoffer completion` prints a tab-completion
script for four shells. Load it once — `gitcoffer` subcommands and flags
then complete as you type:

| Shell | One-time setup |
|---|---|
| bash | `eval "$(gitcoffer completion bash)"` in `~/.bashrc` |
| zsh | `eval "$(gitcoffer completion zsh)"` in `~/.zshrc` — the script loads the completion system itself if the shell has not |
| fish | `gitcoffer completion fish > ~/.config/fish/completions/gitcoffer.fish` |
| PowerShell 7+ | `gitcoffer completion powershell >> $PROFILE` — native-command completion needs pwsh; Windows PowerShell 5.1 is not supported |

## Quick start

Pick the vault path for your platform — Linux `/mnt/usb/…`,
macOS `/Volumes/<volume>/…`, Windows `D:\backups\…` — and substitute it
in the commands below (shown with the Linux path). That Linux path is a
placeholder: on desktop Linux a removable drive usually mounts under
`/run/media/<you>/<drive-label>`, and `/mnt` itself is root-owned —
`lsblk` or `ls /run/media/$USER` lists the real mount points:

```console
$ gitcoffer init /mnt/usb/myproject.coffer
Enter passphrase for the new vault: ********
Repeat passphrase: ********
Vault created: /mnt/usb/myproject.coffer
  id: 3f2a9c0b7e5d41f8a2b6c0d9e4f7135b  format: v2  key slots: 1

$ cd myproject
$ git remote add origin coffer::/mnt/usb/myproject.coffer
$ git push -u origin main
```

From then on, `git pull`, `git fetch`, `git clone`, and VSCode's Sync
button all work against the vault. The passphrase is requested through
git's own credential flow once per operation — as a terminal prompt, as a
native VSCode input box, or silently from a credential helper you have
configured.

On another machine that knows the passphrase:

```console
$ git clone coffer::/mnt/usb/myproject.coffer
```

Everything — every branch, tag, and commit — is reconstructed from the
vault. A git repository is ~40 MB of history? The vault is a complete
backup, not a mirror of your working files.

### Multiple projects: one vault each

A vault is one git repository, exactly like one URL on a public host is
one repository. Two projects pushing `main` into the same vault share
that ref — the second push moves or (with `--force`) overwrites the
first, because that is what pushing two `main`s to one repository
means; git refuses non-fast-forward updates without `--force`, so the
protection is the same as on any remote. Keep one project per vault;
if you deliberately share a vault, give each project its own branch
name (`repo1-main`, `repo2-main`) — everything else (fsck, gc, keys)
treats the vault as a whole.

### Two remotes at once

A vault does not have to replace your host. Keep `origin` on GitHub and
add the vault as a second remote:

```console
$ git remote add vault coffer::/mnt/usb/myproject.coffer
$ git push vault --all
$ git push vault --tags
```

From then on, `git push` — and VSCode's Sync button — still goes to
`origin`, because the branch tracks it; `git push vault` updates the
backup. Share on the host, back up on the drive, from the same clone.

### Passphrases on Windows

Interactive use needs nothing special: git prompts in the terminal, and
VSCode shows its native input box. For scripted use, prefer git's
credential system over GIT_ASKPASS — askpass scripts are awkward in
cmd/batch (a `.bat` `echo` ends lines with CRLF, and any layer that
passes the carriage return into the passphrase breaks authentication;
GitCoffer trims it defensively, but not every tool in the chain does):

```console
$ git config credential.helper store        # or: manager (Credential Manager)
$ printf "protocol=coffer\nhost=coffer\npath=<vault id>\nusername=coffer\npassword=<passphrase>\n\n" | git credential approve
```

The `<vault id>` is printed by `gitcoffer init` when the vault is
created, and again in the header of `gitcoffer status`.

**Why a push may ask for the passphrase twice.** git runs the helper in
two separate stages — `list for-push` (read the vault's refs), then the
actual `push` — and without a configured credential helper nothing is
remembered between them, so both stages prompt. Configure one and you
are asked once per window:

```console
$ git config --global credential.helper 'cache --timeout=3600'  # in-memory, 1 h
$ git config --global credential.helper store                   # plaintext file
```

A `rekey` makes any cached passphrase stale — see the reject command
above.

(In PowerShell, pipe a double-quoted string with `` `n `` line breaks
instead of printf.)

After a successful push the passphrase is approved to git, so a helper
like Windows Credential Manager may cache it. That is the feature
working — but after `gitcoffer rekey` you must evict the cached value
before the next push, or the old passphrase keeps answering (the
authentication-failure error names this fix):

```console
$ printf "protocol=coffer\nhost=coffer\npath=<vault id>\nusername=coffer\n\n" | git credential reject
```

### Nicer remote URLs

Long vault paths — especially with spaces in them — make for clumsy
remotes. Git has a built-in answer, URL rewriting: one config line tells
git that any URL starting with `usb://` really means `coffer::` plus a
vault directory, and from then on remotes can use the short form.

```console
$ git config --global url."coffer::/mnt/usb/".insteadOf "usb://"
$ git remote add origin usb://myproject.coffer
```

The rule lives only in your git config — git rewrites the URL before
every use, so every client resolves `usb://myproject.coffer` to the vault
behind it. Two things to know: the rule is per user and per machine, so a
colleague or a new machine needs the same line; and when the drive's
mount path changes — a new drive letter on Windows, a new mount point on
Linux — updating this one rule fixes every clone at once, with no
`git remote set-url` rounds.

## How it works (one paragraph)

Coffer is a standard
[git remote helper](https://git-scm.com/docs/gitremote-helpers): when git
sees a `coffer::<path>` URL it runs `git-remote-coffer`, which reads the
pushed objects straight from your repository, encrypts them
(Argon2id key derivation, XChaCha20-Poly1305 AEAD), and stores them in the
vault directory; on fetch it does the reverse. Git never notices the
difference, which is why every git client — including VSCode — works
unchanged. The on-disk format is specified in
[format-spec.md](format-spec.md).

## The coffer CLI

| Command | Purpose |
|---|---|
| `gitcoffer init <dir>` | create a new vault (prompts for a new passphrase) |
| `gitcoffer status <dir>` | inspect a vault: format, key slots (passphrase / key-file entries), refs, packs |
| `gitcoffer rekey [-kdf m=…,t=…,p=…] <dir>` | change the passphrase of the slot it opens; `-kdf` sets the new slot's Argon2id cost |
| `gitcoffer key add [-keyfile <path>] [-kdf m=…,t=…,p=…] <dir>` | add a passphrase slot, optionally requiring a key file as a second factor — found by content or `COFFER_KEYFILE`, never a stored path (the flags go before the directory) |
| `gitcoffer key remove <dir> <id>` | remove a key slot (never the last one) |
| `gitcoffer key list <dir>` | list key slots (no passphrase needed) |
| `gitcoffer gc [--prune] [--repack] <dir>` | report orphaned objects, temp files, old generations — `--prune` removes them; `--repack` rebuilds the object files from the current refs so deleted history leaves the disk |
| `gitcoffer fsck <dir>` | verify every structure of the vault |
| `gitcoffer doctor <dir>` | check the environment and the vault, and report |
| `gitcoffer check <dir>` | probe a vault from a script (exit 0 opens, 1 does not open, 100 not a vault) |
| `gitcoffer move <dir> <new-path>` | relocate a vault directory (same-disk moves are atomic; copies are verified before success) |
| `gitcoffer migrate [-yes] <dir>` | convert a v1 vault to format v2 in place (one-way: the 1.0.0 and 1.0.1 binaries then refuse it) |
| `gitcoffer backoff <on/off> <dir>` | toggle the interactive wrong-passphrase delay (gitcoffer's own prompts; needs the passphrase) |
| `gitcoffer export-bundle <dir> <file>` | export the vault as a plain git bundle |
| `gitcoffer version [--json]` | print the build version, the Go toolchain, and the source location (optionally as JSON) |
| `gitcoffer completion <shell>` | print a completion script for bash, zsh, fish, or powershell |
| `gitcoffer help [<command>]` | print detailed usage for one command, or for all of them |

Passphrase prompts read from the terminal (hidden); when stdin is not a
terminal — scripts, CI — each prompt reads one line, so every subcommand
is scriptable.

## Keys and recovery

**There is no passphrase recovery, by design.** The passphrase (plus a
key file, if that slot requires one) is the only way in. A key file adds
a second factor; losing it locks out every slot that requires it.

- Rotate your passphrase on a schedule: `gitcoffer rekey` rewrites only the
  tiny `vault.meta` — object data is never re-encrypted, so it is fast at
  any vault size. Both `rekey` and `key add` accept
  `-kdf m=<KiB>,t=<iterations>,p=<lanes>` to raise the new slot's
  Argon2id cost: guessing a vault's passphrase is an offline attack, and
  each derivation is the price of every guess, forever — so the cost is
  the real hardening (within the supported ceilings; the default is
  m=65536 KiB, t=3, p=4).
- `gitcoffer backoff on <vault>` opts the vault into a gentler extra:
  gitcoffer's own prompts re-ask with a delay (1s, then 4s) after wrong
  passphrases — for a human at a terminal only. Honest scope: this
  slows the casual try-it, nothing more; an attacker guessing offline
  runs their own tools, where nothing we ship can bind them, and any
  counter stored on the medium can be rewound. There is no lockout and
  no self-destruct. Toggling prompts for the current passphrase;
  `gitcoffer key list` shows the state.
- A rekey makes cached credentials stale. If pushes suddenly fail with
  *authentication failed* after a rekey, clear the cached value:
  `printf 'protocol=coffer\nhost=coffer\npath=<vault id>\n\n' | git credential reject`
- Share access with a collaborator or machine by adding a slot
  (`gitcoffer key add`) instead of sharing one passphrase.
- A key-file slot adds a second factor and records no path to its file;
  [Key files](#key-files) below explains where the file is looked for.

### Key files

A key-file slot needs the passphrase *and* a key file. The slot records
only what the key file's bytes hash to — never its path — so the vault
header reveals neither a user name nor where the second factor lives.
Coffer finds the file by that hash, looking in a fixed order:

1. at the path named by the `COFFER_KEYFILE` environment variable, if
   its content matches;
2. in the folder holding the vault;
3. in the vault folder itself (a shallow, bounded search — at most
   1,000 entries per directory, regular files up to 1 MiB).

That allows two setups:

- **Next to the vault.** Put the key file in the folder holding the
  vault and the pair travels freely between machines and drive letters.
  Bear in mind that the file then sits on the same drive as the
  ciphertext: whoever holds the drive holds both factors. Convenient,
  but no protection against a stolen drive.
- **Elsewhere — the stronger setup.** Keep the key file on another disk
  or in your home directory, and point `COFFER_KEYFILE` at it on every
  machine that opens the vault:

  ```bash
  export COFFER_KEYFILE=~/.keys/project.key              # Linux / macOS: the shell profile
  setx COFFER_KEYFILE "%USERPROFILE%\keys\project.key"   # Windows: run once; new terminals see it
  ```

  `gitcoffer key add` says when this applies. Applications started
  from the desktop may not see shell-profile variables — the macOS
  note in [Install](#install) applies here too (`launchctl setenv
  COFFER_KEYFILE <path>`, or start the editor from a terminal).

A key file that is missing — or whose content changed — keeps its slot
closed, and the error says which. `gitcoffer doctor` reports where each
key file was found, or that it is missing.

Slots added by versions before 1.0.2 recorded the key file's exact path
and still read that path first; only when it is gone does the lookup
above take over. To stop recording a path, add a new slot with the same
key file and remove the old one. Binaries older than 1.0.2 cannot use a
path-less slot; the vault's other slots still open it there.

**Recovering on a fresh machine:** install git and Coffer, mount the
medium, `git clone coffer::<path>`, enter the passphrase. Keeping a copy
of the release archive next to the vault is a convenience for offline
bootstrapping, never a dependency.

## Leaving, and being sure you can

`gitcoffer export-bundle <vault> <file.bundle>` decrypts the vault into a
standard git bundle that stock git alone can clone or verify — the exit
path needs neither Coffer nor the vault format. The bundle file itself
is plaintext, so store it accordingly. The bundle is a point-in-time
snapshot: a push that lands while the export runs is simply not in it
(export never blocks writers). `gitcoffer doctor <vault>` gives a
one-shot health report of the environment and the vault; boundaries of
what is supported (LFS content, submodules, sha256, shallow clones,
FAT32 file-size caps) are listed in
[support-matrix.md](support-matrix.md).

## Maintenance

- `gitcoffer fsck` verifies every AEAD seal, the manifest chain, and every
  object's checksum; run it when a medium had a rough day — and on a
  schedule anyway: after big pushes, or once a month, to catch a failing
  medium early. It reports the
  first divergence per structure and never attempts recovery. When it
  reports an unreadable manifest generation, re-push from the original
  repository anything that was acknowledged just before the failure —
  the damaged generation is quarantined by the next push, and
  `gitcoffer gc --prune` would otherwise reclaim its objects.
- `gitcoffer gc` reports reclaimable space from interrupted pushes
  (orphaned object files), leftover temp files, and old manifest
  generations; `--prune` performs the deletion. It refuses to delete
  anything if any manifest generation fails to decrypt. Running gc
  without flags reports only; `--prune` deletes. One honest caveat: the
  vault is a remote, not an immutable archive — and plain gc reclaims
  only crash debris, because an object file written by a push that also
  carried a since-deleted branch stays referenced as long as any object
  in it is reachable.
- `gitcoffer gc --repack` reclaims deleted history for real: every
  object file is decrypted, git rebuilds one pack from the current
  refs' history, and the vault keeps exactly that. Objects under
  deleted refs physically leave the medium — when that matters (a
  secret committed by mistake), this is the command. The trade: the
  recovery manifest generations are dropped along with the old packs,
  and until you repack, treat deleted-but-once-pushed history as still
  on the disk, encrypted. An interrupted repack leaves a vault that
  opens; the next `gc --prune` (or another repack) sweeps the leftovers.
- Both commands serialize with writers through the vault lock; concurrent
  pushes queue safely rather than corrupting.

### Checking a vault on a schedule

`gitcoffer check <vault-directory>` answers one question — does the
vault open with its passphrase? — and encodes the answer in its exit
code, so scripts and schedulers can branch on it:

| Exit code | Meaning |
|---|---|
| 0 | the vault opened |
| 1 | the path holds a vault that does not open — wrong passphrase, or damage |
| 100 | not a vault, or the path is unreachable (a drive can be unplugged) |

`check` proves only that the vault opens. Run `gitcoffer fsck` for full
verification; a schedule that runs both catches a failing medium early.

A scheduled run has no keyboard, but the check needs the passphrase.
Put it in a file and feed that file on stdin. Protect the file with
permissions: an attacker who can read it can open the vault. Keeping it
on the machine that already holds the plaintext repository grants an
attacker nothing new; do not copy it onto the vault drive itself.

Store it once. Linux and macOS:

```bash
umask 077
printf '%s\n' 'your-passphrase' > ~/.coffer-pass
```

Windows (PowerShell; the passphrase must be ASCII — see the note below):

```powershell
"your-passphrase" | Out-File -Encoding ascii $env:USERPROFILE\.coffer-pass
```

Then schedule the checks — a nightly `check` and a monthly `fsck`. On
Linux and macOS (`crontab -e`), name the binary by its full path: cron's
`PATH` is just `/usr/bin:/bin`, so a `gitcoffer` installed in
`~/.local/bin` (the guide's Install path) or Homebrew's bin directory
would never run — every night would report a failure that does not
exist. Each failing run appends the exit code and where to look, and a
passing run appends its one summary line, to a log file:

```cron
30 3 * * * "$HOME/.local/bin/gitcoffer" check "/mnt/usb/myproject.coffer" < "$HOME/.coffer-pass" >> "$HOME/.coffer-check.log" 2>&1 || echo "coffer check FAILED (exit $?) for myproject — see $HOME/.coffer-check.log" >> "$HOME/.coffer-check.log" 2>&1
0 4 1 * * "$HOME/.local/bin/gitcoffer" fsck "/mnt/usb/myproject.coffer" < "$HOME/.coffer-pass" >> "$HOME/.coffer-check.log" 2>&1 || echo "coffer fsck FAILED (exit $?) for myproject — see $HOME/.coffer-check.log" >> "$HOME/.coffer-check.log" 2>&1
```

Scheduling notes, so the check actually reaches you:

- The log-file recipe above needs no mail system. The classic
  alternative — `|| echo …` alone, relying on cron mailing the output —
  requires a configured mail agent (sendmail), which most desktop Linux
  systems and stock macOS lack; without one, the output is silently
  dropped. On macOS, launchd is the modern scheduler (cron is
  deprecated but still present), and a cron or launchd job reading
  files under `~/Documents`, `~/Desktop`, or iCloud Drive needs Full
  Disk Access — the `~/.coffer-pass` file and `/Volumes/…` vault paths
  in this recipe are unaffected.
- An exit code of 1 can also mean the passphrase file was missing or
  unreadable (the message says so, in the log) — check the log before
  suspecting the vault.
- If you prefer cron mail after all, drop the `>> … 2>&1` redirects:
  prompts are silent for non-interactive runs, so a passing run prints
  only its summary line.

Windows: Task Scheduler records the exit code as the task's Last Run
Result (0 = the vault opened). PowerShell's `-Command` reports only 0
or 1 for any other native exit code, so the recipe ends with
`exit $LASTEXITCODE` to pass gitcoffer's own code through:

```bat
schtasks /create /tn "Coffer check" /sc daily /st 03:30 /tr "powershell -NoProfile -Command ""Get-Content $env:USERPROFILE\.coffer-pass | gitcoffer check D:\backups\myproject.coffer; exit $LASTEXITCODE"""
```

Two encoding caveats for the Windows recipe. First, `Out-File
-Encoding ascii` silently replaces every non-ASCII character with `?`,
and a passphrase containing a double quote needs quoting care in both
the file and the `/tr` line — for a passphrase with anything beyond
plain ASCII letters, digits, and punctuation, use pwsh 7 instead of
`powershell` (5.1): write the file with `utf8NoBOM` and pipe through
pwsh 7 as well. Second, an ASCII-only passphrase round-trips exactly;
there is nothing to configure.

### Moving a vault

A vault is a self-contained directory, so moving it to another disk or
folder is safe whenever no push is running:

```bash
gitcoffer move "/mnt/usb/myproject.coffer" "/mnt/usb2/myproject.coffer"   # Linux
gitcoffer move "/Volumes/Backup/myproject.coffer" "/Volumes/New/myproject.coffer"   # macOS
gitcoffer move D:\backups\myproject.coffer E:\myproject.coffer            # Windows
```

On one filesystem the move is a single atomic rename. Across filesystems
the vault is copied while writers are frozen out, and the copy is opened
and fscked before the command reports success — only then are you asked
whether to delete the source (answering no, or running from a script,
keeps it as the natural backup). The source is never modified along the
way.

Afterwards every clone needs one line — the command prints it for you:

```bash
git remote set-url origin "coffer::/mnt/usb2/myproject.coffer"
```

One caveat: a key-file slot must still find its key file from the new
location (see [Key files](#key-files)). A file inside the moved vault
travels along; one named by `COFFER_KEYFILE` keeps answering; one sitting
in the folder being left behind does not follow — `move` flags it, and
the fix is to copy the key file into the new folder or to point
`COFFER_KEYFILE` at it. Slots added by versions before 1.0.2 recorded an
exact path, and `move` flags those too when the move invalidates the
path. Passphrase-only vaults move without any caveat.

Host↔vault relocations are a different operation (moving a project to or
from GitHub): those are the plain-git migration steps in the README, not
this command.

### Upgrading a vault to format v2

Format v2 changes one thing: each manifest's authentication is bound to
its generation number, so a rolled-back manifest (an older generation's
bytes re-filed under a newer generation's name) is rejected instead of
warned about. Everything else — structures, key slots, object files — is
identical. New vaults are created on v2 directly; `migrate` is for
vaults made by older versions:

```bash
gitcoffer migrate "/mnt/usb/myproject.coffer"
```

The command asks for confirmation; a script passes `-yes`. fsck must
pass first, and the vault never leaves its directory: only vault.meta
and the manifest generations are rewritten — object data is untouched,
disk usage does not double, clones keep their URLs. An interrupted
migration is finished by running the command again.

The upgrade is one-way: the 1.0.0 and 1.0.1 binaries refuse a v2 vault
with an explicit version error. On a drive you hand to another machine,
migrate only when that machine runs GitCoffer 1.0.2 or newer. `status`
and `doctor` print a hint on v1 vaults.

## Troubleshooting

| Symptom | Meaning and fix |
|---|---|
| `not a coffer vault` on push | The remote URL does not point at a vault. Check the path, or run `gitcoffer init`. |
| `authentication failed` on every operation | Wrong passphrase, or a credential helper answers with a stale value (common right after a rekey). Evict it with the `git credential reject` line above. |
| `key file for slot N: no file matching it was found ...` | A key-file slot cannot find its key file: nothing with the recorded content is in the folder holding the vault or in the vault folder, and `COFFER_KEYFILE` is unset or names another file (the error says which). Put the key file back next to the vault — any copy with the original bytes — or set `COFFER_KEYFILE` to its path. |
| `... no longer matches the key file recorded for this slot (content changed)` | A slot added before 1.0.2 records an exact path, and the file there has different bytes now. Restore the original key file, or add a new slot with the new file and remove the old one. |
| `key file ... no such file` / `... is not a regular file` | A slot with a recorded path (earlier versions), or a `COFFER_KEYFILE` value: the file is missing there, or is a symlink, device, or oversized (>1 MiB) file — refused, because such a path comes from on-medium metadata and must not be read blindly. Name the real file, restore it, or add a new slot. |
| Push refused: repository is shallow | The push came from a depth-limited clone, whose history is truncated. Run `git fetch --unshallow` against its current origin and push again. |
| Push or fetch refused: repository uses sha256 object ids | The vault format speaks sha1 object ids. Re-create the repository with the default sha1 format (`git init` without `--object-format=sha256`). |
| LFS repository: push fails with `batch request: missing protocol` | Expected: git-lfs does not support `coffer::` remotes. The vault stores only the LFS pointer files (the push prints a warning). Remove the lfs pre-push hook if you want the pointers in the vault, and back the LFS objects up separately. |
| Push refused: newest manifest generation unreadable | The newest vault index is damaged; an older state is being served. Run `gitcoffer fsck`, then simply push again — the damaged generation is quarantined automatically. Re-push from the original repository anything that reported ok just before the failure (gc --prune would otherwise reclaim it). |
| Push refused: the vault inventory has grown beyond the manifest limit | The vault index is capped at 8 MiB (roughly 150–200k stored objects) and rewrites wholesale on every push; very large repositories hit this ceiling. The vault is intact — see the support matrix's scale boundary. |
| Push refused: non-fast-forward | The vault's branch would be overwritten by unrelated or rewritten history. Fetch and merge first; `--force` overwrites deliberately — the overwritten commits stay on the medium, encrypted, until `gitcoffer gc --repack` removes them. |
| `git pull` does nothing after `origin` was switched to the vault; VSCode shows "Publish Branch" | The branch still tracks the old remote — standard git behavior, not a helper fault. The helper attaches the branch by itself after a push, or after a fetch that transfers something (it prints what it did). When nothing was transferred, attach once by hand: `git branch --set-upstream-to=origin/<branch> <branch>`. If the local branch name differs from the vault's, `git checkout -B <vault-branch> origin/<vault-branch>` instead. |
| `another coffer operation is writing` | A concurrent writer holds the vault lock. On Windows, a crashed holder's lock is stolen as soon as its pid is detected dead; on any platform, if you are certain none is running you can delete `<vault>/vault.lock` directly. |
| Clone of a non-`main` repository checks out an empty tree | Fixed long before 1.0.0: the alphabetically first branch is advertised as HEAD. If you still see this, update both binaries to the current release. |

## Security notes

The threat model, in full, is [threat-model.md](threat-model.md). In
short: the medium at rest reveals only file count, approximate sizes, and
timestamps — never content, file names, or ref names. Coffer does not
protect a host that is compromised *while* the vault is open, and it
provides no deniability. The vault format is public, never changes
under an existing vault, and is pinned by published
[test vectors](test-vectors.json).
