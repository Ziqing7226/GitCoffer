package main

// The detailed help behind `gitcoffer help`, `gitcoffer help <command>`,
// and `-h`/`--help`. The text is self-contained on purpose: a person —
// or a program driving the CLI — can operate every command from this
// output alone, without opening the documentation. The short usage()
// block stays on the error paths, where brevency matters.

import (
	"errors"
	"fmt"
	"strings"
)

// errUsage marks a usage error (unknown command, wrong argument count).
// main turns it into exit code 2 — the code scripts branch on — instead
// of the exit 1 that runtime failures use.
var errUsage = errors.New("usage error")

// commandDoc is one command's section of the help text.
type commandDoc struct {
	name    string // canonical name ("init", "key")
	summary string // one-line purpose, shown in the command list
	detail  string // indented paragraphs; usage comes from the registry
}

// commandDocs is the help registry, in display order. Adding a command
// means adding an entry here (and the guard tests keep this list, the
// usage block, and the docs in sync).
var commandDocs = []commandDoc{
	{
		name:    "init",
		summary: "create a new encrypted vault",
		detail: `Create a new, empty vault at <vault-directory>; parent
directories are created as needed. Prompts for a new passphrase twice.
Refuses to run when a vault already exists at the path.`,
	},
	{
		name:    "status",
		summary: "inspect a vault",
		detail: `Shows vault facts first — format version, id, creation
time, key-slot count, manifest generations on disk — without a
passphrase. Then prompts for the passphrase and lists the refs (branches
and tags) and object packs the vault holds. Prints a warning when the
newest manifest generation is unreadable or the manifest chain is
broken; both are reasons to run fsck. On a v1 vault it prints the
one-line hint to run migrate.`,
	},
	{
		name:    "rekey",
		summary: "change the passphrase of the slot it opens",
		detail: `Prompts for the current passphrase, then for the new one
(twice). Only vault.meta is rewritten; object data is not re-encrypted,
and the other key slots keep working.`,
	},
	{
		name:    "key",
		summary: "manage key slots (add, remove, list)",
		detail: `A vault opens when any one of its key slots matches. Every
slot is independent, so a forgotten passphrase can be replaced with a
remembered one via rekey.

  gitcoffer key add [-keyfile <path>] [-kdf m=…,t=…,p=…] <vault-directory>
      Add a slot: prompts for the current passphrase, then for the new
      passphrase twice. With -keyfile the slot additionally requires
      that key file; the file is created with random bytes when it does
      not exist. The slot records no path — only what the file's bytes
      hash to — so the vault header never says where the second factor
      lives. The file is found by content: at the path named by the
      COFFER_KEYFILE environment variable, or among the files in the
      folder holding the vault and in the vault folder itself. A key
      file kept away from the vault (the stronger setup) therefore needs
      COFFER_KEYFILE on every machine that opens the vault, and key add
      says so when that applies. A vault holds at most 16 slots.

  gitcoffer key remove <vault-directory> <slot-id>
      Remove one slot by its id (see key list). The last remaining slot
      cannot be removed.

  gitcoffer key list <vault-directory>
      List the slots — id, input type, KDF parameters — without a
      passphrase.

Losing every passphrase and key file makes the vault permanently
unreadable; there is no recovery back door. Keep a second slot (or a
backed-up key file) on any vault that matters.`,
	},
	{
		name:    "gc",
		summary: "report reclaimable space, or reclaim it (--prune, --repack)",
		detail: `Prompts for the passphrase, then reports space the vault
could reclaim: object files referenced by no manifest generation, temp
files left by interrupted writes, and manifest generations beyond the
vault's kept bound. Without --prune nothing is deleted. With --prune the
listed items are removed. gc never deletes when any manifest generation
fails to decrypt — repair the vault with fsck first.

--repack reclaims deleted history for real: every object file is
decrypted and git rebuilds one pack from the current refs, so objects
under deleted refs physically leave the medium. The recovery
generations are dropped with the old packs — space is traded for the
fallback window, deliberately. An interrupted repack leaves a vault
that opens; run gc --prune (or repack again) to sweep the leftovers.`,
	},
	{
		name:    "fsck",
		summary: "verify every structure of the vault",
		detail: `Prompts for the passphrase, then verifies the whole vault:
key-slot shapes, manifest authentication and chain, the ref inventory,
and every object's checksum and plaintext size. Prints each finding as
it goes and exits non-zero when errors are found. Run it after a big
push, or about once a month — a failing drive is caught early, while
recovery is still easy.`,
	},
	{
		name:    "doctor",
		summary: "check the environment and the vault (no passphrase)",
		detail: `Runs without a passphrase. Checks the environment — git
version, whether git-remote-coffer is discoverable on PATH — and the
vault: vault.meta shape, where each key file comes from (found by
content next to the vault, named by COFFER_KEYFILE, or missing),
filesystem traits (for example the FAT-family 4 GiB single-file cap),
leftover locks and temp files. Failures exit non-zero; warnings do
not. On a v1 vault it prints the one-line hint to run migrate.`,
	},
	{
		name:    "check",
		summary: "probe a vault for scripts (exit 0 / 1 / 100)",
		detail: `Prompts for the passphrase, then answers one question: does
the vault open? The answer is the exit code — 0 the vault opened, 1 the
path holds a vault that does not open (wrong passphrase or damage), 100
not a vault or unreachable (a drive can be unplugged). Serving an older
manifest generation prints a warning but still exits 0: a recoverable
vault must not read as missing. fsck verifies every structure; check
only proves the vault opens. The user guide's Maintenance section has
the cron and Task Scheduler recipes.`,
	},
	{
		name:    "move",
		summary: "relocate a vault directory (source never modified)",
		detail: `Moves the vault to <new-path>. The source is never modified,
so the worst outcome is a cleaned-up partial target. Refused when the
source is not a vault, is being written to, or the target exists
non-empty (or is itself a vault) or lies inside the source.

On one filesystem the move is a single atomic rename. Across
filesystems the vault is copied under its writer lock and the copy is
verified (opened and fscked) before success is reported; only then does
the command ask whether to remove the source — declining, or a
non-interactive run, keeps it as the natural backup.

After the move, every clone needs one line (printed for you):
git remote set-url origin "coffer::<new-path>". Key-file slots the move
separates from their key file are flagged — a file recorded at a path
the move invalidates (slots from earlier versions), or one sitting in
the folder being left behind — and a target on an
online or synced filesystem gets a word of caution — detected by
filesystem type, so some cloud-sync folders that report as ordinary
disks are not caught.`,
	},
	{
		name:    "migrate",
		summary: "convert a v1 vault to format v2, in place",
		detail: `Converts a v1 vault to format v2 without leaving the directory:
only vault.meta and the manifest generations are rewritten — object data
is untouched, so nothing is re-encrypted, disk usage does not double,
and clones keep their URLs. v2 binds each manifest's generation number
into its authentication, so a rolled-back manifest is rejected instead
of warned about.

fsck must pass first; damaged vaults get repaired, not migrated. An
interrupted migration is finished by running the command again.

This is a one-way door: the 1.0.0 and 1.0.1 binaries refuse a v2
vault. On a drive you hand to another machine, migrate only when that
machine runs GitCoffer 1.0.2 or newer. The command asks for
confirmation; a non-interactive run needs -yes after reading the
warning. New vaults are created on v2 directly, so this command is only
for vaults made by older versions.`,
	},
	{
		name:    "backoff",
		summary: "toggle the interactive wrong-passphrase delay",
		detail: `Turns the interactive-attempt backoff on or off; toggling
prompts for the current passphrase. With it on, gitcoffer's own
passphrase prompts re-ask after wrong attempts with a progressive delay
(1s, then 4s) — for a human at a terminal only; scripts and pipes keep
the single classic attempt.

Honest scope: guessing a vault's passphrase is an offline attack — an
attacker with the medium runs their own tools against the sealed slot,
where no delay we ship can bind them, and any counter on the medium can
be rewound. This slows only the casual try-it path, and there is no
lockout and no self-destruct. The real defenses are passphrase entropy
and the per-guess Argon2id cost, which key add and rekey can raise
via -kdf within the supported ceilings.`,
	},
	{
		name:    "export-bundle",
		summary: "export the vault as a plain git bundle",
		detail: `Prompts for the passphrase, then decrypts the vault into
<output.bundle> — a standard git bundle any git can clone from, with no
Coffer installed. This is the exit path back to plain git. The output
file is unencrypted; store it accordingly. An existing file is never
overwritten.`,
	},
	{
		name:    "version",
		summary: "print the build version, the Go toolchain, and the source location",
		detail: `Prints two lines: the release version (or the commit a source
build came from), then the Go toolchain the binary was built with and
where its source lives — download it there to build gitcoffer
yourself. With --json prints {"version":"...","go_version":"...",
"source":"..."} instead, for scripts and editors.`,
	},
	{
		name:    "completion",
		summary: "print a shell completion script",
		detail: `Prints a completion script for bash, zsh, fish, or
powershell. The user guide's Install section shows where each shell
loads it from.`,
	},
	{
		name:    "help",
		summary: "print this help",
		detail: `With no arguments prints the full help — every command,
how passphrase prompts behave, and the exit codes. With a command name
prints that command's section only. Running gitcoffer on its own, with
no command at all, prints the short command list and exits 0.`,
	},
}

// findCommandDoc looks up a command by name; "key add" and friends fall
// back to their parent command's section.
func findCommandDoc(name string) *commandDoc {
	for i := range commandDocs {
		if commandDocs[i].name == name {
			return &commandDocs[i]
		}
	}
	return nil
}

// helpUsage is the invocation line shown for one command.
func helpUsage(name string) string {
	switch name {
	case "init", "status", "fsck", "doctor", "check":
		return "gitcoffer " + name + " <vault-directory>"
	case "rekey":
		return "gitcoffer rekey [-kdf m=…,t=…,p=…] <vault-directory>"
	case "move":
		return "gitcoffer move <vault-directory> <new-path>"
	case "migrate":
		return "gitcoffer migrate [-yes] <vault-directory>"
	case "backoff":
		return "gitcoffer backoff <on|off> <vault-directory>"
	case "key":
		return "gitcoffer key add [-keyfile <path>] [-kdf m=…,t=…,p=…] <vault-directory>\n    " +
			"gitcoffer key remove <vault-directory> <slot-id>\n    " +
			"gitcoffer key list <vault-directory>"
	case "gc":
		return "gitcoffer gc [--prune] [--repack] <vault-directory>"
	case "export-bundle":
		return "gitcoffer export-bundle <vault-directory> <output.bundle>"
	case "version":
		return "gitcoffer version [--json]"
	case "completion":
		return "gitcoffer completion <bash|zsh|fish|powershell>"
	case "help":
		return "gitcoffer help [<command>]"
	}
	return "gitcoffer " + name
}

const helpOverview = `GitCoffer stores a git repository inside an encrypted directory
called a vault. A vault is a plain folder on any disk you choose — a USB
drive, a second internal disk, a mounted share. Git talks to it through
a remote URL of the form

    coffer::<vault-directory>

The coffer:: scheme tells git to run the git-remote-coffer helper, which
ships in the same package as this command and must be on PATH (doctor
checks that). Nothing runs as a server and nothing touches the network:
push and fetch read and write files in the vault directory, encrypted
under the vault's passphrase.

A typical first run:

    gitcoffer init /mnt/usb/myproject.coffer              # Linux
    gitcoffer init /Volumes/Backup/myproject.coffer       # macOS
    gitcoffer init D:\backups\myproject.coffer            # Windows

    cd myproject
    git remote add origin "coffer::/mnt/usb/myproject.coffer"
    git push -u origin main
`

const helpTail = `PASSPHRASE PROMPTS

Every passphrase prompt reads from the terminal with echo off. When
stdin is not a terminal — under a script or another program — the same
prompt reads one line from stdin instead, so vaults can be driven
without a human at the keyboard. A passphrase must not be empty and
must not contain control characters. After the passphrase is proven
correct, the helper hands it to git's credential system, so a
configured credential helper can remember it (the user guide lists the
recipes).

EXIT CODES

0    the command succeeded
1    the command ran and failed (wrong passphrase, damaged vault,
     refused operation)
2    usage error: unknown command, wrong argument count, bad flag
100   check only: the path holds no vault, or is unreachable (a drive
     can be unplugged)

Running gitcoffer with no arguments prints the command list on stdout
and exits 0 — a request for help, not an error. -h, --help, and help
print this text and exit 0 too. git-remote-coffer, started by hand with
no arguments, prints a note on what it is and exits 0 as well; git
always starts it with a URL.

ENVIRONMENT

COFFER_KEYFILE   the path of a key file for key-file slots (see key
                 add). Its content must match the slot; for a vault
                 whose slots it does not match it is simply not used.

WORDS THIS HELP USES

vault     the encrypted directory holding one repository
coffer::  the git URL scheme that addresses a vault
slot      one passphrase (plus optional key file) that opens the vault;
          slots are independent — any one of them opening is enough
manifest the encrypted index of refs and object files; each push writes
          a new numbered generation, and older ones are kept for
          recovery

DOCUMENTATION

User guide, format specification, threat model, support matrix:
https://github.com/Ziqing7226/GitCoffer
`

// fullHelp renders the complete `gitcoffer help` output.
func fullHelp() string {
	var b strings.Builder
	b.WriteString("gitcoffer " + versionString() + " — manage encrypted git vaults\n\n")
	b.WriteString("usage: gitcoffer <command> [arguments]\n\n")
	b.WriteString("OVERVIEW\n\n")
	b.WriteString(indent(helpOverview))
	b.WriteString("\n\nCOMMANDS\n\n")
	for i := range commandDocs {
		doc := &commandDocs[i]
		fmt.Fprintf(&b, "%s\n    %s\n\n", helpUsage(doc.name), doc.summary)
		b.WriteString(indent(doc.detail))
		b.WriteString("\n\n")
	}
	b.WriteString(helpTail)
	return b.String()
}

// commandHelp renders the `gitcoffer help <command>` output.
func commandHelp(doc *commandDoc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n    %s\n\n", helpUsage(doc.name), doc.summary)
	b.WriteString(indent(doc.detail))
	b.WriteString("\n\nRun `gitcoffer help` for every command.\n")
	return b.String()
}

// indent shifts a paragraph block four spaces for the layout above.
func indent(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "    " + l
		}
	}
	return strings.Join(lines, "\n")
}

// helpCmd implements `gitcoffer help [command]`.
func helpCmd(args []string) error {
	if len(args) == 0 {
		fmt.Print(fullHelp())
		return nil
	}
	name := strings.Join(args, " ")
	doc := findCommandDoc(name)
	if doc == nil && len(args) > 1 {
		doc = findCommandDoc(args[0]) // "key add" -> the key section
	}
	if doc == nil {
		return fmt.Errorf("%w: unknown command %q — run `gitcoffer help` to list every command", errUsage, name)
	}
	fmt.Print(commandHelp(doc))
	return nil
}

// usageHint is the pointer line every per-command usage error carries,
// so a bad invocation still leads to the detailed help.
func usageHint(command string) string {
	return "Run `gitcoffer help " + command + "` for what the command does."
}
