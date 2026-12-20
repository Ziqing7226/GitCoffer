// Command gitcoffer manages vaults: init creates one, and the other
// commands inspect, maintain, and move it. `gitcoffer help` describes
// every command from the terminal.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Ziqing7226/GitCoffer/internal/bundle"
	"github.com/Ziqing7226/GitCoffer/internal/crypto"
	"github.com/Ziqing7226/GitCoffer/internal/vault"
	"golang.org/x/term"
)

// version is stamped at release time via -ldflags "-X main.version=…".
// Source builds fall back to the VCS information the Go toolchain embeds
// (revision and commit time), so a self-built binary identifies exactly
// what it was built from instead of a generic placeholder.
var version = ""

// sanitizePath strips control characters (including terminal escape
// sequences) from a path that originated in vault.meta before printing.
func sanitizePath(p string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, p)
}

// sourceURL is the published home of the source. `gitcoffer version`
// points here so a user who wants to build the program knows where the
// code is.
const sourceURL = "https://github.com/Ziqing7226/GitCoffer"

// pseudoVersion matches the module versions `go install …@<branch>`
// produces (vX.Y.Z-0.<time>-<commit>); their real anchor is the commit
// hash, not the synthetic version string.
var pseudoVersion = regexp.MustCompile(`-0\.[0-9]{14}-([0-9a-f]{12})$`)

// versionInfo is what `gitcoffer version` reports about a build, and
// its structured form with --json: the version, the Go toolchain the
// binary was built with, and where its source lives.
type versionInfo struct {
	Version   string `json:"version"`
	GoVersion string `json:"go_version"`
	Source    string `json:"source"`
}

// sourceLink is where the source of a build with this version string
// lives: the tag for a release, the commit for a repository build or a
// branch install, the repository itself when neither is known.
func sourceLink(version string) string {
	if rev, ok := strings.CutPrefix(version, "development build from commit "); ok {
		return sourceURL + "/commit/" + strings.Fields(rev)[0]
	}
	if m := pseudoVersion.FindStringSubmatch(version); m != nil {
		return sourceURL + "/commit/" + m[1]
	}
	if strings.HasPrefix(version, "v") && !strings.ContainsAny(version, " ()") {
		return sourceURL + "/tree/" + version
	}
	return sourceURL
}

// versionInfoNow describes the running binary.
func versionInfoNow() versionInfo {
	v := versionString()
	return versionInfo{
		Version:   v,
		GoVersion: runtime.Version(),
		Source:    sourceLink(v),
	}
}

// versionString renders the version line: the stamped release version,
// or the embedded VCS revision for source builds.
func versionString() string {
	info, _ := debug.ReadBuildInfo()
	var rev, commitDate, mainVersion string
	dirty := false
	if info != nil {
		mainVersion = info.Main.Version
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.time":
				commitDate = s.Value
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}
	}
	return renderVersion(version, mainVersion, rev, commitDate, dirty)
}

// renderVersion is the pure decision table behind `gitcoffer version`:
//   - release archives carry the -ldflags stamp;
//   - `go install …@vX` builds carry the module version in BuildInfo;
//   - a plain build inside the repository reports the commit it was
//     built from;
//   - only a context-free build falls back to the generic note.
func renderVersion(stamped, mainVersion, rev, commitDate string, dirty bool) string {
	if stamped != "" {
		return stamped
	}
	// A plain build inside the repository has VCS info; prefer the commit
	// line over the derived pseudo-version (vTAG.0.<time>-<hash>), which
	// is noisy. `go install …@vX` builds carry the module version but no
	// VCS info — that exact tag is what those users expect to see.
	if rev != "" {
		if len(rev) > 12 {
			rev = rev[:12]
		}
		suffix := ""
		if commitDate != "" {
			suffix = " (" + commitDate + ")"
		}
		if dirty {
			suffix += " (modified)"
		}
		return "development build from commit " + rev + suffix
	}
	if mainVersion != "" && mainVersion != "(devel)" {
		return mainVersion
	}
	return "development build"
}

func main() {
	if len(os.Args) < 2 {
		// No arguments asks for the command list; it is not an error.
		// It prints to stdout and exits 0. Package validators run a
		// freshly installed command exactly this way and route any
		// non-zero exit to a human reviewer (winget's pipeline does, and
		// the first submission needed that review for this exit alone).
		fmt.Printf("gitcoffer %s — manage encrypted git vaults\n\n", versionString())
		fmt.Print(usageText())
		return
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = initCmd(os.Args[2:])
	case "status":
		err = statusCmd(os.Args[2:])
	case "rekey":
		err = rekeyCmd(os.Args[2:])
	case "version":
		err = versionCmd(os.Args[2:])
	case "completion":
		err = completionCmd(os.Args[2:])
	case "key":
		if len(os.Args) < 3 {
			fmt.Fprint(os.Stderr, "gitcoffer: key needs a subcommand — add, remove, or list\n\n")
			usage()
			os.Exit(2)
		}
		switch os.Args[2] {
		case "add":
			err = keyAddCmd(os.Args[3:])
		case "remove":
			err = keyRemoveCmd(os.Args[3:])
		case "list":
			err = keyListCmd(os.Args[3:])
		default:
			fmt.Fprintf(os.Stderr, "gitcoffer: unknown key subcommand %q\n\n", os.Args[2])
			usage()
			os.Exit(2)
		}
	case "gc":
		err = gcCmd(os.Args[2:])
	case "fsck":
		err = fsckCmd(os.Args[2:])
	case "doctor":
		err = doctorCmd(os.Args[2:])
	case "check":
		err = checkCmd(os.Args[2:])
	case "move":
		err = moveCmd(os.Args[2:])
	case "migrate":
		err = migrateCmd(os.Args[2:])
	case "backoff":
		err = backoffCmd(os.Args[2:])
	case "export-bundle":
		err = exportBundleCmd(os.Args[2:])
	case "help", "-h", "--help":
		err = helpCmd(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "gitcoffer: unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0) // the flag package already printed the command's usage
		}
		fmt.Fprintf(os.Stderr, "gitcoffer: %v\n", err)
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// versionCmd prints the version — the version line, then one line
// naming the Go toolchain and the source location — or the same facts
// as a JSON object for scripts and IDE integrations.
func versionCmd(args []string) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print the version as a JSON object")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer version [--json]")
		fmt.Fprintln(os.Stderr, usageHint("version"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}
	v := versionInfoNow()
	if !*asJSON {
		fmt.Printf("gitcoffer %s\n", v.Version)
		fmt.Printf("built with %s — source: %s (download it there to build gitcoffer yourself)\n", v.GoVersion, v.Source)
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// usage prints the short command list on stderr, for usage errors.
func usage() {
	fmt.Fprint(os.Stderr, usageText())
}

// usageText is the short command list: what a usage error prints on
// stderr, and what a bare `gitcoffer` prints on stdout. The detailed
// text lives in help.go.
func usageText() string {
	return `usage: gitcoffer <command> [arguments] — run ` + "`gitcoffer help`" + ` for details

  gitcoffer init <vault-directory>              create a new encrypted vault
  gitcoffer status <vault-directory>            inspect a vault (refs need the passphrase)
  gitcoffer rekey [-kdf m=…,t=…,p=…] <dir>      change the passphrase of the slot it opens
  gitcoffer key add [-keyfile <path>] [-kdf …] <dir>
                                                add a key slot
  gitcoffer key remove <dir> <slot-id>          remove a key slot (never the last one)
  gitcoffer key list <dir>                      list key slots (no passphrase needed)
  gitcoffer gc [--prune] [--repack] <dir>       remove orphans/temp/old generations; --repack rebuilds the packs (default: report only)
  gitcoffer fsck <vault-directory>              verify every structure of the vault
  gitcoffer doctor <vault-directory>            check the environment and the vault, and report
  gitcoffer check <vault-directory>             probe for scripts: 0 opens, 1 vault that does not open, 100 not a vault
  gitcoffer move <vault-dir> <new-path>         relocate a vault directory (source is never modified)
  gitcoffer migrate [-yes] <vault-dir>          convert a v1 vault to format v2 in place (one-way)
  gitcoffer backoff <on|off> <vault-dir>        toggle the interactive wrong-passphrase delay (needs the passphrase)
  gitcoffer export-bundle <vault-dir> <file>    export the vault as a plain git bundle
  gitcoffer version [--json]                    print the build version, the Go toolchain, and the source location
  gitcoffer completion <bash|zsh|fish|powershell>
                                                print a shell completion script
  gitcoffer help [<command>]                    print detailed usage for one command or all
`
}

func initCmd(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer init <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("init"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		os.Exit(2)
	}
	dir := fs.Arg(0)
	if _, err := os.Stat(filepath.Join(dir, "vault.meta")); err == nil {
		return fmt.Errorf("refusing to overwrite existing vault at %s — if a previous init was interrupted before finishing, delete the directory and run init again", dir)
	}

	first, err := promptPassword("Enter passphrase for the new vault")
	if err != nil {
		return err
	}
	second, err := promptPassword("Repeat passphrase")
	if err != nil {
		return err
	}
	if len(first) == 0 {
		return errors.New("passphrase must not be empty")
	}
	if string(first) != string(second) {
		return errors.New("passphrases do not match")
	}
	// Control characters (including newlines) would corrupt git's
	// credential wire format — the passphrase travels through it.
	for _, r := range first {
		if r < 0x20 || r == 0x7f {
			return errors.New("passphrase must not contain control characters")
		}
	}

	s, err := vault.Create(dir, string(first), crypto.DefaultParams())
	if err != nil {
		return err
	}
	fmt.Printf("Vault created: %s\n  id: %s\n  format: v%d\n  key slots: %d\n",
		dir, s.Meta().ID, s.Meta().FormatVersion, len(s.Meta().Slots))
	return nil
}

func statusCmd(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer status <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("status"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		os.Exit(2)
	}
	dir := fs.Arg(0)

	meta, err := vault.ReadMeta(dir)
	if err != nil {
		return err
	}
	fmt.Printf("vault: %s\n  format: v%d\n  id: %s\n  created: %s\n  key slots: %d\n",
		dir, meta.FormatVersion, meta.ID, meta.Created.Format("2006-01-02 15:04:05 MST"), len(meta.Slots))
	if meta.FormatVersion < crypto.CurrentFormatVersion {
		fmt.Println("  [hint] this vault is on format v1 — `gitcoffer migrate` upgrades it to v2, in place (one-way: the 1.0.0 and 1.0.1 binaries then refuse this vault)")
	}
	fmt.Printf("  manifest generations on disk: %s\n", generationList(vault.GenerationNums(dir)))

	s, _, err := openVaultInteractive(dir)
	if err != nil {
		return err
	}
	m := s.Manifest()
	names := make([]string, 0, len(m.Refs))
	for name := range m.Refs {
		names = append(names, name)
	}
	sort.Strings(names)
	if f := s.FallbackFromGeneration(); f > 0 {
		fmt.Printf("  [warn] newest manifest generation %d is unreadable - showing generation %d; run gitcoffer fsck\n",
			f, s.ManifestNum())
	}
	if g := s.ChainBrokenGeneration(); g > 0 {
		fmt.Printf("  [warn] manifest generation %d does not chain to its predecessor - possible rollback; run gitcoffer fsck\n", g)
	}
	fmt.Printf("  current generation: %d\n  refs (%d):\n", s.ManifestNum(), len(names))
	for _, name := range names {
		fmt.Printf("    %s %s\n", m.Refs[name].OID, name)
	}
	var objects, bytesStored int64
	for _, pack := range m.Packs {
		objects += int64(len(pack.Objects))
		bytesStored += pack.Size
	}
	fmt.Printf("  packs: %d (objects listed: %d, plaintext %s)\n",
		len(m.Packs), objects, humanBytes(bytesStored))
	return nil
}

// stdinLines buffers non-terminal stdin across prompts: a fresh reader
// per prompt would swallow lines it buffered ahead.
var stdinLines *bufio.Reader

// promptPassword reads one passphrase after printing label. On a terminal
// it is hidden; when stdin is not a terminal (scripts, tests) one line is
// read instead — the same channel typing would use, so nothing is weaker.
func promptPassword(label string) (string, error) {
	// The label is for a human at a terminal. Non-terminal stdin —
	// scripts, schedulers reading a passphrase file — stays silent: a
	// printed prompt would mail noise from every scheduled run.
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, label+":")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	if stdinLines == nil {
		stdinLines = bufio.NewReader(os.Stdin)
	}
	line, err := stdinLines.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// promptNewPassword asks for a new passphrase twice and requires a
// non-empty match.
func promptNewPassword() (string, error) {
	first, err := promptPassword("New passphrase")
	if err != nil {
		return "", err
	}
	if first == "" {
		return "", errors.New("passphrase must not be empty")
	}
	for _, r := range first {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("passphrase must not contain control characters")
		}
	}
	second, err := promptPassword("Repeat new passphrase")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("passphrases do not match")
	}
	return first, nil
}

// openWithPrompt opens a vault after prompting for its passphrase.
func openWithPrompt(dir string) (*vault.Store, error) {
	s, _, err := openVaultInteractive(dir)
	return s, err
}

// openVaultInteractive opens a vault after prompting, honoring the
// vault's opt-in interactive backoff: with it on and a human at the
// terminal, a wrong passphrase re-prompts with a progressive delay —
// anti-casual only. Anything else keeps the classic single shot.
func openVaultInteractive(dir string) (*vault.Store, string, error) {
	retry := vault.BackoffEnabled(dir) && term.IsTerminal(int(os.Stdin.Fd()))
	return openWithRetries(dir, retry, realBackoffDelay)
}

// openWithRetries prompts up to three attempts. Only authentication
// failures retry — a damaged vault or an input error fails once, as
// before. delay runs between attempts (its argument is the attempt
// number about to start); tests inject a no-op.
func openWithRetries(dir string, retry bool, delay func(attempt int)) (*vault.Store, string, error) {
	const attempts = 3
	var pass string
	var lastErr error
	for try := 1; try <= attempts; try++ {
		if try > 1 {
			fmt.Fprintf(os.Stderr, "wrong passphrase (attempt %d of %d)\n", try-1, attempts)
			if retry {
				delay(try)
			}
		}
		var err error
		pass, err = promptPassword("Passphrase")
		if err != nil {
			// Name the failed read: a scheduled run with a missing or
			// unreadable passphrase file must not look like a vault
			// problem (exit 1 either way, but the message differs).
			return nil, "", fmt.Errorf("could not read a passphrase (%v) — a scheduled run feeds it from a file on stdin; see the user guide's schedule recipe", err)
		}
		s, err := vault.Open(dir, pass)
		if err == nil {
			return s, pass, nil
		}
		lastErr = err
		if !retry || !errors.Is(err, crypto.ErrAuth) {
			return nil, "", err
		}
	}
	return nil, "", lastErr
}

// realBackoffDelay sleeps (attempt-1)^2 seconds — 1s before the second
// attempt, 4s before the third.
func realBackoffDelay(attempt int) {
	d := time.Duration(attempt-1) * time.Duration(attempt-1) * time.Second
	fmt.Fprintf(os.Stderr, "waiting %s before the next prompt (interactive backoff)\n", d)
	time.Sleep(d)
}

// parseFlags parses a command's flags, mapping every parse failure to
// the usage-error exit code (2) — the stated contract in the help text
// — while flag.ErrHelp keeps its own exit-0 handling in main.
func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	return nil
}

func vaultDirArg(fs *flag.FlagSet) string {
	if fs.NArg() != 1 {
		fs.Usage()
		os.Exit(2)
	}
	return fs.Arg(0)
}

func rekeyCmd(args []string) error {
	fs := flag.NewFlagSet("rekey", flag.ContinueOnError)
	kdf := fs.String("kdf", "", "Argon2id cost for the re-sealed slot, m=<KiB>,t=<iterations>,p=<lanes> (subset allowed; default m=65536,t=3,p=4)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer rekey [-kdf m=…,t=…,p=…] <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("rekey"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir := vaultDirArg(fs)

	params, err := parseKDFParams(*kdf)
	if err != nil {
		return err
	}
	warnIfWeakerThanDefault(params)
	s, err := openWithPrompt(dir)
	if err != nil {
		return err
	}
	newPass, err := promptNewPassword()
	if err != nil {
		return err
	}
	if err := s.RekeyParams(newPass, params); err != nil {
		return err
	}
	fmt.Printf("Passphrase replaced for slot %d — vault.meta rewritten, object data untouched\n", s.OpenedSlotID())
	fmt.Println("If a credential helper cached the old passphrase, clear it before the next push (see the user guide's rekey note)")
	return nil
}

func keyAddCmd(args []string) error {
	fs := flag.NewFlagSet("key add", flag.ContinueOnError)
	keyfile := fs.String("keyfile", "", "require this key file in addition to the passphrase (created with random bytes if missing)")
	kdf := fs.String("kdf", "", "Argon2id cost for the new slot, m=<KiB>,t=<iterations>,p=<lanes> (subset allowed; default m=65536,t=3,p=4)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer key add [-keyfile <path>] [-kdf m=…,t=…,p=…] <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("key add"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir := vaultDirArg(fs)

	params, err := parseKDFParams(*kdf)
	if err != nil {
		return err
	}
	warnIfWeakerThanDefault(params)
	s, err := openWithPrompt(dir)
	if err != nil {
		return err
	}
	newPass, err := promptNewPassword()
	if err != nil {
		return err
	}
	_, statErr := os.Stat(*keyfile)
	created := *keyfile != "" && statErr != nil
	added, err := s.AddSlotWithReport(newPass, *keyfile, params)
	if err != nil {
		return err
	}
	if *keyfile == "" {
		fmt.Printf("Slot %d added (input: passphrase)\n", added.ID)
		return nil
	}
	if created {
		fmt.Printf("Slot %d added (input: passphrase + key file)\n  key file created: %s\n", added.ID, added.Keyfile)
	} else {
		fmt.Printf("Slot %d added (input: passphrase + key file)\n  key file: %s\n", added.ID, added.Keyfile)
	}
	// The slot records no path, so the user must know where it will look
	// for the file — a key file kept away from the vault needs the
	// environment variable, and the moment of adding is when to say so.
	if added.Findable {
		fmt.Println("  the slot records no path — it recognizes the key file by its content, in the folder holding the vault")
	} else {
		fmt.Printf("  the slot records no path, and this file is not in the folder holding the vault — opening the vault needs %s=%s in the environment, on every machine that uses it\n",
			vault.KeyfileEnv, added.Keyfile)
	}
	fmt.Println("  back the key file up separately from the vault — losing it locks this slot out")
	return nil
}

func keyRemoveCmd(args []string) error {
	fs := flag.NewFlagSet("key remove", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer key remove <vault-directory> <slot-id>")
		fmt.Fprintln(os.Stderr, usageHint("key remove"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		fs.Usage()
		os.Exit(2)
	}
	dir := fs.Arg(0)
	id, err := strconv.Atoi(fs.Arg(1))
	if err != nil {
		return fmt.Errorf("slot id must be an integer: %v", err)
	}

	s, err := openWithPrompt(dir)
	if err != nil {
		return err
	}
	if err := s.RemoveSlot(id); err != nil {
		return err
	}
	fmt.Printf("Slot %d removed\n", id)
	return nil
}

func keyListCmd(args []string) error {
	fs := flag.NewFlagSet("key list", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer key list <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("key list"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir := vaultDirArg(fs)

	meta, err := vault.ReadMeta(dir)
	if err != nil {
		return err
	}
	fmt.Printf("vault %s — %d key slot(s):\n", meta.ID, len(meta.Slots))
	if meta.Backoff {
		fmt.Println("  interactive backoff: on (gitcoffer's own prompts re-ask with a delay after wrong attempts — terminals only)")
	}
	for _, sl := range meta.Slots {
		input := "passphrase"
		keyfile := ""
		if sl.Input == "passphrase+keyfile" {
			input = "passphrase + key file"
			if sl.Keyfile != "" {
				// A slot made by an earlier version, which recorded the path.
				keyfile = "  key file: " + sanitizePath(sl.Keyfile)
			} else {
				keyfile = "  key file: found by content (the folder holding the vault, or " + vault.KeyfileEnv + ")"
			}
		}
		fmt.Printf("  slot %d: input %s, kdf %s (m=%d t=%d p=%d)%s\n",
			sl.ID, input, sl.KDF.Algo, sl.KDF.M, sl.KDF.T, sl.KDF.P, keyfile)
	}
	return nil
}

func gcCmd(args []string) error {
	fs := flag.NewFlagSet("gc", flag.ContinueOnError)
	prune := fs.Bool("prune", false, "actually delete what gc finds (without it, gc only reports)")
	repackFlag := fs.Bool("repack", false, "rebuild the vault's object files from the current refs, so deleted history physically leaves the medium (drops the recovery generations)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer gc [--prune] [--repack] <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("gc"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir := vaultDirArg(fs)

	_, pass, err := openVaultInteractive(dir)
	if err != nil {
		return err
	}
	if *repackFlag {
		fmt.Fprintln(os.Stderr, "Repacking: decrypting every object file and rebuilding one from the current refs (this can take a while)")
		res, err := bundle.Repack(dir, pass)
		if err != nil {
			return err
		}
		fmt.Printf("repacked %d ref(s): %d objects in %s\n", res.Refs, res.Objects, res.NewPack)
		for _, n := range res.OldGenerations {
			fmt.Printf("removed manifest generation %d\n", n)
		}
		for _, p := range res.OldPacks {
			fmt.Printf("removed old object file %s\n", p)
		}
		fmt.Printf("plaintext held: %s -> %s — unreachable objects no longer exist in the vault\n",
			humanBytes(res.PlainBytesBefore), humanBytes(res.PlainBytesAfter))
		fmt.Println("the recovery generations are gone with them; the current refs are untouched")
		if !*prune {
			return nil
		}
	}
	if !*prune {
		rep, err := vault.GCDryRun(dir, pass)
		if err != nil {
			return err
		}
		for _, name := range rep.RemovedObjects {
			fmt.Printf("would remove orphaned object %s\n", name)
		}
		for _, name := range rep.RemovedTmp {
			fmt.Printf("would remove temp file %s\n", name)
		}
		for _, n := range rep.PrunedGenerations {
			fmt.Printf("would prune manifest generation %d\n", n)
		}
		fmt.Printf("gc report: would remove %d object(s), %d temp file(s), %d generation(s), freeing %s (pass --prune to delete)\n",
			len(rep.RemovedObjects), len(rep.RemovedTmp), len(rep.PrunedGenerations), humanBytes(rep.BytesFreed))
		return nil
	}
	rep, err := vault.GC(dir, pass)
	if err != nil {
		return err
	}
	for _, name := range rep.RemovedObjects {
		fmt.Printf("removed orphaned object %s\n", name)
	}
	for _, name := range rep.RemovedTmp {
		fmt.Printf("removed temp file %s\n", name)
	}
	for _, n := range rep.PrunedGenerations {
		fmt.Printf("pruned manifest generation %d\n", n)
	}
	fmt.Printf("gc complete: %d object(s), %d temp file(s), %d generation(s) removed, %s freed\n",
		len(rep.RemovedObjects), len(rep.RemovedTmp), len(rep.PrunedGenerations), humanBytes(rep.BytesFreed))
	return nil
}

func fsckCmd(args []string) error {
	fs := flag.NewFlagSet("fsck", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer fsck <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("fsck"))
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir := vaultDirArg(fs)

	_, pass, err := openVaultInteractive(dir)
	if err != nil {
		return err
	}
	findings, err := vault.Fsck(dir, pass)
	if err != nil {
		return err
	}
	errs := 0
	for _, f := range findings {
		fmt.Println(f)
		if f.Err {
			errs++
		}
	}
	if errs > 0 {
		return fmt.Errorf("fsck found %d error(s)", errs)
	}
	fmt.Println("fsck complete: no errors found")
	return nil
}

func generationList(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// parseKDFParams parses the -kdf flag: m=<KiB>,t=<iterations>,p=<lanes>,
// any subset (unspecified fields keep the recommended defaults). The
// salt is generated per slot at seal time.
func parseKDFParams(spec string) (crypto.Argon2Params, error) {
	params := crypto.DefaultParams()
	if spec == "" {
		return params, nil
	}
	for _, kv := range strings.Split(spec, ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return params, fmt.Errorf("malformed -kdf %q — expected m=<KiB>,t=<iterations>,p=<lanes>", spec)
		}
		n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32)
		if err != nil {
			return params, fmt.Errorf("-kdf %s: %v", k, err)
		}
		switch strings.TrimSpace(k) {
		case "m":
			params.M = uint32(n)
		case "t":
			params.T = uint32(n)
		case "p":
			params.P = uint32(n)
		default:
			return params, fmt.Errorf("unknown -kdf field %q — expected m, t, or p", k)
		}
	}
	if err := crypto.ValidateParams(params); err != nil {
		return params, fmt.Errorf("kdf parameters out of bounds: %v", err)
	}
	return params, nil
}

// warnIfWeakerThanDefault notes a cost choice below the recommended
// defaults — a valid choice with a strong passphrase or key file, but
// not the hardening the flag exists for.
func warnIfWeakerThanDefault(params crypto.Argon2Params) {
	def := crypto.DefaultParams()
	if params.M < def.M || params.T < def.T {
		fmt.Fprintf(os.Stderr, "note: this slot's Argon2id cost (m=%d KiB, t=%d) is below the recommended default (m=%d, t=%d) — every offline guess against it is cheaper; fine with a strong passphrase or key file, not a hardening choice\n",
			params.M, params.T, def.M, def.T)
	}
}
