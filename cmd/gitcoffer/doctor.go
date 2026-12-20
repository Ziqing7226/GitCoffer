package main

// coffer doctor: a read-only health check for the environment and a
// vault — git and helper discoverability, meta shape, key-file presence,
// filesystem characteristics, leftover state. Failures exit non-zero;
// warnings do not.

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Ziqing7226/GitCoffer/internal/crypto"
	"github.com/Ziqing7226/GitCoffer/internal/vault"
)

type diag struct {
	failed bool
}

func (d *diag) ok(format string, args ...any) {
	fmt.Printf("[ok]   "+format+"\n", args...)
}

func (d *diag) warn(format string, args ...any) {
	fmt.Printf("[warn] "+format+"\n", args...)
}

func (d *diag) fail(format string, args ...any) {
	d.failed = true
	fmt.Printf("[fail] "+format+"\n", args...)
}

func (d *diag) hint(format string, args ...any) {
	fmt.Printf("[hint] "+format+"\n", args...)
}

func doctorCmd(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gitcoffer doctor <vault-directory>")
		fmt.Fprintln(os.Stderr, usageHint("doctor"))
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
	d := &diag{}

	// Environment: git version and helper discoverability.
	if out, err := exec.Command("git", "--version").Output(); err != nil {
		d.fail("git not runnable on PATH (%v)", err)
	} else if v, ok := parseGitVersion(string(out)); !ok {
		d.warn("cannot parse git version %q", string(out))
	} else if v < 230 {
		d.fail("git %d.%d is older than the supported floor 2.30 (remote-helper object-format)", v/100, v%100)
	} else {
		d.ok("git %d.%d supports the remote-helper protocol", v/100, v%100)
	}
	if _, err := exec.LookPath("git-remote-coffer"); err != nil {
		d.fail("git-remote-coffer not found on PATH — pushes and clones cannot reach the vault")
	} else {
		d.ok("git-remote-coffer discoverable on PATH")
	}

	// Vault structure: no passphrase needed for these.
	meta, err := vault.ReadMeta(dir)
	switch {
	case errors.Is(err, vault.ErrNotVault):
		d.fail("%v", err)
	case err != nil:
		d.fail("vault.meta unreadable: %v", err)
	default:
		d.ok("vault.meta valid: format v%d, id %s, %d key slot(s)", meta.FormatVersion, meta.ID, len(meta.Slots))
		if meta.FormatVersion < crypto.CurrentFormatVersion {
			d.hint("this vault is on format v1 — `gitcoffer migrate` upgrades it to v2, in place (one-way: the 1.0.0 and 1.0.1 binaries then refuse this vault)")
		}
		for _, sl := range meta.Slots {
			if sl.Input != "passphrase+keyfile" {
				continue
			}
			if sl.Keyfile == "" {
				// A slot that records no path: its key file is named by
				// COFFER_KEYFILE or found by content next to the vault.
				if _, path, source, kerr := vault.LocateKeyfile(dir, sl); kerr == nil {
					if source == vault.KeyfileFromEnv {
						d.ok("slot %d key file named by %s: %s", sl.ID, vault.KeyfileEnv, sanitizePath(path))
					} else {
						d.ok("slot %d key file found by content next to the vault: %s", sl.ID, sanitizePath(path))
					}
				} else {
					d.warn("slot %d key file missing: %s", sl.ID, keyfileDetail(kerr))
				}
				continue
			}
			// The presence probe reads the recorded path verbatim
			// (control characters are legal file-name bytes); only the
			// display is sanitized.
			probe := sl.Keyfile
			if !filepath.IsAbs(probe) {
				probe = filepath.Join(dir, probe)
			}
			info, serr := os.Lstat(probe)
			path := sanitizePath(probe)
			switch {
			case serr != nil && sl.KeyfileID != "":
				// The recorded path is gone; the key file may have
				// traveled with the vault (a move between machines or
				// drive letters) — check whether it is recognizable
				// next to the vault or named by COFFER_KEYFILE.
				if _, found, _, ferr := vault.LocateKeyfile(dir, sl); ferr == nil {
					d.ok("slot %d key file found by content at %s (recorded path %s is gone — to stop recording a path, add a new slot with gitcoffer key add and remove this one)", sl.ID, sanitizePath(found), path)
				} else {
					d.warn("slot %d key file missing: %s (that slot cannot open until restored — a matching file next to the vault, or %s, also opens it)", sl.ID, path, vault.KeyfileEnv)
				}
			case serr != nil:
				d.warn("slot %d key file missing: %s (that slot cannot open until restored)", sl.ID, path)
			case !info.Mode().IsRegular():
				d.warn("slot %d key file is not a regular file: %s", sl.ID, path)
			default:
				d.ok("slot %d key file present: %s", sl.ID, path)
			}
		}
	}
	gens := vault.GenerationNums(dir)
	if len(gens) == 0 {
		d.fail("no manifest generations on disk")
	} else {
		d.ok("manifest generations on disk: %s", generationList(gens))
	}

	// Media and leftover state.
	if fsName, known := filesystemName(dir); known {
		fsName = strings.ToLower(fsName)
		if fatMedia(fsName) {
			d.warn("filesystem %s caps single files at 4 GiB; a single object file larger than that cannot be written", fsName)
		} else {
			d.ok("filesystem %s", fsName)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "vault.lock")); err == nil {
		d.warn("a vault.lock is present — a write may be running, or a crashed one left it (auto-recovered after the staleness window)")
	}
	objDir := filepath.Join(dir, "obj")
	entries, err := os.ReadDir(objDir)
	switch {
	case err != nil:
		d.fail("object directory unreadable: %v", err)
	default:
		objs, tmps, bytes := 0, 0, int64(0)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if filepath.Ext(e.Name()) == ".tmp" {
				tmps++
				continue
			}
			// macOS Finder drops AppleDouble and .DS_Store files on
			// FAT/exFAT media — foreign junk gc removes, not objects.
			name := e.Name()
			if strings.HasPrefix(name, "._") || name == ".DS_Store" {
				continue
			}
			objs++
			if info, ierr := e.Info(); ierr == nil {
				bytes += info.Size()
			}
		}
		d.ok("object files: %d (%s ciphertext)", objs, humanBytes(bytes))
		// Root-level temp leftovers (interrupted manifest writes) count
		// too — the same files gc sweeps.
		rootEntries, rerr := os.ReadDir(dir)
		if rerr == nil {
			for _, e := range rootEntries {
				if !e.IsDir() && filepath.Ext(e.Name()) == ".tmp" {
					tmps++
				}
			}
		}
		if tmps > 0 {
			d.warn("%d temp leftover(s) — gitcoffer gc removes them", tmps)
		}
	}

	if d.failed {
		return fmt.Errorf("doctor found problems")
	}
	fmt.Println("doctor complete: no failures")
	return nil
}

// keyfileDetail is a key-file lookup failure without its "key file for
// slot N:" prefix — the caller already names the slot.
func keyfileDetail(err error) string {
	var kf *vault.KeyfileError
	if errors.As(err, &kf) {
		return kf.Detail
	}
	return err.Error()
}

// fatMedia reports whether a (lowercase) filesystem name is a FAT
// family whose 4 GiB single-file cap can reject vault object writes.
// Platform probes report different spellings: vfat/msdos on Linux,
// msdos on macOS, FAT/FAT12/FAT16/FAT32 on Windows.
func fatMedia(fsName string) bool {
	return fsName == "vfat" || fsName == "msdos" || strings.HasPrefix(fsName, "fat")
}

var gitVersionRe = regexp.MustCompile(`git version (\d+)\.(\d+)`)

func parseGitVersion(out string) (int, bool) {
	m := gitVersionRe.FindStringSubmatch(out)
	if m == nil {
		return 0, false
	}
	major, err1 := strconv.Atoi(m[1])
	minor, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return major*100 + minor, true
}
