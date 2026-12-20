package vault

// Key files without a path in the header (the 1.1.0 plan's no-path
// item, riding on content recognition): a slot added since records only
// the SHA-256 of its key file's bytes, never a path — so vault.meta
// carries no text that can reveal a username or where the second factor
// lives — and the file is located by content: through COFFER_KEYFILE, or
// in the folder holding the vault and the vault directory itself. Slots
// made by earlier versions recorded a path and keep opening from it.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ziqing7226/GitCoffer/internal/crypto"
)

func TestKeyfileRecognitionAfterMove(t *testing.T) {
	home := t.TempDir() // "the old machine"
	vaultDir := filepath.Join(home, "usb", "project.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(home, "usb", "coffer.key") // next to the vault
	if err := os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSlot("second", keyfile); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, sl := range s.Meta().Slots {
		if sl.KeyfileID != "" {
			id = sl.KeyfileID
		}
	}
	if id != crypto.Hash([]byte("0123456789abcdef0123456789abcdef")) {
		t.Fatalf("AddSlot did not record the key-file id: %q", id)
	}

	// The whole set moves to "a new machine": old paths gone.
	newHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(newHome, "usb"), 0o755); err != nil {
		t.Fatal(err)
	}
	newVault := filepath.Join(newHome, "usb", "project.coffer")
	if err := os.Rename(vaultDir, newVault); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(keyfile, filepath.Join(newHome, "usb", "coffer.key")); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(newVault, "second")
	if err != nil {
		t.Fatalf("moved vault does not open via key-file recognition: %v", err)
	}
	if got := s2.OpenedSlotID(); got != 1 {
		t.Fatalf("opened slot = %d, want the key-file slot 1", got)
	}

	// Recognition is by content, not presence: a different file next to
	// the vault must not satisfy the slot.
	if err := os.Remove(filepath.Join(newHome, "usb", "coffer.key")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newHome, "usb", "coffer.key"), []byte("different-bytes-entirely-0123"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(newVault, "second"); err == nil || !strings.Contains(err.Error(), "no key slot accepts") {
		t.Fatalf("wrong key-file content accepted: %v", err)
	}

	// The passphrase slot still opens the moved vault throughout.
	if _, err := Open(newVault, "pass"); err != nil {
		t.Fatalf("passphrase slot broken by the move: %v", err)
	}
}

// TestChangedKeyfileContentRejected: a slot records no path, so there is
// no "recorded path" to compare against — but recognition is by content,
// not presence. A file with different bytes where the key file used to
// be must not satisfy the slot, and the error says what was looked for.
func TestChangedKeyfileContentRejected(t *testing.T) {
	vaultDir, keyfile, _ := keyfileVault(t)
	os.WriteFile(keyfile, []byte("fedcba9876543210fedcba9876543210"), 0o600)
	_, err := Open(vaultDir, "second")
	if err == nil || !strings.Contains(err.Error(), "no file matching it was found") ||
		!strings.Contains(err.Error(), "content changed") {
		t.Fatalf("changed key-file content accepted or not explained: %v", err)
	}
}

// TestChangedKeyfileContentAtRecordedPathRejected: for a slot made by an
// earlier version (path recorded), a file with different bytes AT the
// recorded path is refused with the precise "content changed" error — it
// is never skipped for a candidate elsewhere.
func TestChangedKeyfileContentAtRecordedPathRejected(t *testing.T) {
	vaultDir, keyfile, _ := keyfileVault(t)
	recordPath(t, vaultDir, keyfile)
	os.WriteFile(keyfile, []byte("fedcba9876543210fedcba9876543210"), 0o600)
	_, err := Open(vaultDir, "second")
	if err == nil || !strings.Contains(err.Error(), "no longer matches") {
		t.Fatalf("changed key-file content accepted: %v", err)
	}
}

func TestRekeyRefreshesKeyfileID(t *testing.T) {
	home := t.TempDir()
	vaultDir := filepath.Join(home, "v.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(home, "coffer.key")
	os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600)
	if _, err := s.AddSlot("second", keyfile); err != nil {
		t.Fatal(err)
	}
	// Rotate the passphrase OF THE FIRST SLOT (the one this session
	// opened), then check the key-file slot's id survives the rewrite.
	if err := s.Rekey("third"); err != nil {
		t.Fatal(err)
	}
	meta, err := ReadMeta(vaultDir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sl := range meta.Slots {
		if sl.KeyfileID != "" {
			found = true
			if sl.KeyfileID != crypto.Hash([]byte("0123456789abcdef0123456789abcdef")) {
				t.Fatalf("key-file id drifted after rekey: %s", sl.KeyfileID)
			}
		}
	}
	if !found {
		t.Fatal("key-file id lost after rekey")
	}
	if _, err := Open(vaultDir, "second"); err != nil {
		t.Fatalf("key-file slot broken after rekey: %v", err)
	}
}

// TestPreRecognitionSlotGetsNoRecognition pins the honest boundary: a
// slot without keyfile_id (made by a binary before 1.0.2, which
// recorded only the path and no hash) is NOT recognized by content — the file
// sitting next to the vault does not satisfy it.
func TestPreRecognitionSlotGetsNoRecognition(t *testing.T) {
	vaultDir, keyfile, _ := keyfileVault(t)
	// The pre-1.0.2 slot shape: a recorded path and no content hash.
	recordPath(t, vaultDir, keyfile)
	rewriteSlot(t, vaultDir, func(sl *crypto.Slot) { sl.KeyfileID = "" })

	// The recorded path dies, but a byte-identical copy sits right next
	// to the vault under a new name — recognition territory. A hash-less
	// slot must not use it.
	if err := os.Rename(keyfile, filepath.Join(filepath.Dir(keyfile), "renamed.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(vaultDir, "second"); err == nil {
		t.Fatal("a pre-recognition slot opened via content recognition")
	}
	// Restoring the file at its recorded path works, as documented.
	if err := os.Rename(filepath.Join(filepath.Dir(keyfile), "renamed.key"), keyfile); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(vaultDir, "second"); err != nil {
		t.Fatalf("slot broken with the key file back at its recorded path: %v", err)
	}
}

// keyfileVault makes a vault with a passphrase slot ("pass") and a
// key-file slot ("second") whose key file sits in the folder holding
// the vault — where content recognition looks. It returns the vault
// directory, the key file, and the store that added the slot.
func keyfileVault(t *testing.T) (vaultDir, keyfile string, s *Store) {
	t.Helper()
	home := t.TempDir()
	vaultDir = filepath.Join(home, "v.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile = filepath.Join(home, "coffer.key")
	if err := os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSlot("second", keyfile); err != nil {
		t.Fatal(err)
	}
	return vaultDir, keyfile, s
}

// recordPath turns the vault's path-less key-file slot into the shape
// earlier versions wrote — the key file's path recorded next to its
// hash — so tests can pin how those slots keep opening.
func recordPath(t *testing.T, vaultDir, keyfile string) {
	t.Helper()
	rewriteSlot(t, vaultDir, func(sl *crypto.Slot) {
		if sl.Input == crypto.InputPassphraseKeyfile {
			sl.Keyfile = keyfile
		}
	})
}

// rewriteSlot edits the slots of the vault at vaultDir (opened with the
// helper vault's passphrase) through a freshly opened store and writes
// them back — the shape-rewriting primitive of these tests.
func rewriteSlot(t *testing.T, vaultDir string, edit func(*crypto.Slot)) {
	t.Helper()
	s, err := Open(vaultDir, "pass")
	if err != nil {
		t.Fatal(err)
	}
	for i := range s.meta.Slots {
		edit(&s.meta.Slots[i])
	}
	if err := s.rewriteMeta(); err != nil {
		t.Fatal(err)
	}
}

func keyfileSlot(t *testing.T, vaultDir string) crypto.Slot {
	t.Helper()
	meta, err := ReadMeta(vaultDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, sl := range meta.Slots {
		if sl.Input == crypto.InputPassphraseKeyfile {
			return sl
		}
	}
	t.Fatal("no key-file slot in the vault")
	return crypto.Slot{}
}

// TestNewKeyfileSlotRecordsNoPath is the point of the no-path item: the
// header of a vault with a key-file slot carries no path text at all —
// nothing that can reveal a username or where the second factor lives —
// only the hash the slot recognizes its file by.
func TestNewKeyfileSlotRecordsNoPath(t *testing.T) {
	vaultDir, keyfile, _ := keyfileVault(t)
	sl := keyfileSlot(t, vaultDir)
	if sl.Keyfile != "" || sl.KeyfileID != crypto.Hash([]byte("0123456789abcdef0123456789abcdef")) {
		t.Fatalf("slot = %+v, want no path and the key file's hash", sl)
	}
	raw, err := os.ReadFile(filepath.Join(vaultDir, metaName))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{keyfile, filepath.Base(keyfile), "coffer.key", `"keyfile"`} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("vault.meta carries path text %q:\n%s", leak, raw)
		}
	}
	// The findable file next to the vault opens the slot, and the add
	// reported that it would.
	s, err := Open(vaultDir, "pass")
	if err != nil {
		t.Fatal(err)
	}
	added, err := s.AddSlotWithReport("third", keyfile, weakParams())
	if err != nil {
		t.Fatal(err)
	}
	if added.Keyfile != keyfile || !added.Findable {
		t.Fatalf("report = %+v, want the key file path and Findable", added)
	}
}

// TestKeyfileFromEnvironment covers the stronger setup: the key file
// lives away from the vault, so nothing next to the vault matches, and
// COFFER_KEYFILE is the way in. A variable naming another file is
// reported, never silently accepted — and never fatal for a vault whose
// key file IS next to it.
func TestKeyfileFromEnvironment(t *testing.T) {
	home := t.TempDir()
	vaultDir := filepath.Join(home, "usb", "project.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(home, "elsewhere", "coffer.key") // another place entirely
	if err := os.MkdirAll(filepath.Dir(keyfile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	added, err := s.AddSlotWithReport("second", keyfile, weakParams())
	if err != nil {
		t.Fatal(err)
	}
	if added.Findable {
		t.Fatalf("a key file away from the vault reported as Findable: %+v", added)
	}

	// Without the variable the slot cannot find its file, and the error
	// names the way out.
	_, err = Open(vaultDir, "second")
	if err == nil || !strings.Contains(err.Error(), KeyfileEnv+" is not set") {
		t.Fatalf("key file away from the vault opened without %s, or the error hides it: %v", KeyfileEnv, err)
	}
	// The passphrase slot is unaffected throughout.
	if _, err := Open(vaultDir, "pass"); err != nil {
		t.Fatal(err)
	}

	// A variable naming some other file is not accepted, and is named.
	other := filepath.Join(home, "other.key")
	os.WriteFile(other, []byte("not-the-key-file-bytes-at-all-xxxx"), 0o600)
	t.Setenv(KeyfileEnv, other)
	_, err = Open(vaultDir, "second")
	if err == nil || !strings.Contains(err.Error(), "is not this slot's key file") {
		t.Fatalf("a non-matching %s accepted or not named: %v", KeyfileEnv, err)
	}

	// The right file: the slot opens, through the environment.
	t.Setenv(KeyfileEnv, keyfile)
	s2, err := Open(vaultDir, "second")
	if err != nil {
		t.Fatalf("%s-named key file did not open the slot: %v", KeyfileEnv, err)
	}
	if s2.OpenedSlotID() != 1 {
		t.Fatalf("opened slot %d, want the key-file slot 1", s2.OpenedSlotID())
	}
	if _, path, source, err := LocateKeyfile(vaultDir, keyfileSlot(t, vaultDir)); err != nil || path != keyfile || source != KeyfileFromEnv {
		t.Fatalf("LocateKeyfile = %q %v %v, want the environment file", path, source, err)
	}

	// A variable set for another vault must not break one whose key
	// file sits next to it: the non-matching file is skipped, the
	// search still runs.
	t.Setenv(KeyfileEnv, other)
	vaultDir2, _, _ := keyfileVault(t)
	if _, err := Open(vaultDir2, "second"); err != nil {
		t.Fatalf("a %s for another vault broke a vault with its key file next to it: %v", KeyfileEnv, err)
	}
}

// TestLegacyPathSlotKeepsOpeningFromRecordedPath: slots made by earlier
// versions recorded the path, and open from it exactly as before —
// even when the content search would find nothing, and even when
// COFFER_KEYFILE names some other file. Only when the path is gone
// does recognition take over.
func TestLegacyPathSlotKeepsOpeningFromRecordedPath(t *testing.T) {
	home := t.TempDir()
	vaultDir := filepath.Join(home, "v.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(home, "keys", "coffer.key") // away from the vault
	if err := os.MkdirAll(filepath.Dir(keyfile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSlot("second", keyfile); err != nil {
		t.Fatal(err)
	}
	recordPath(t, vaultDir, keyfile)
	other := filepath.Join(home, "other.key")
	os.WriteFile(other, []byte("not-the-key-file-bytes-at-all-xxxx"), 0o600)
	t.Setenv(KeyfileEnv, other)

	if _, path, source, err := LocateKeyfile(vaultDir, keyfileSlot(t, vaultDir)); err != nil || path != keyfile || source != KeyfileFromPath {
		t.Fatalf("recorded path not used first: %q %v %v", path, source, err)
	}
	// The path disappears; the set "moved together": a copy of the key
	// file is now next to the vault. Recognition finds it.
	moved := filepath.Join(home, "coffer.key")
	if err := os.Rename(keyfile, moved); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(vaultDir, "second")
	if err != nil {
		t.Fatalf("legacy slot did not fall back to recognition: %v", err)
	}
	// A rekey of that slot keeps its recorded path (and refreshes the
	// hash) — earlier versions' slots are never rewritten in shape.
	if err := s2.Rekey("third"); err != nil {
		t.Fatal(err)
	}
	if got := keyfileSlot(t, vaultDir); got.Keyfile != keyfile {
		t.Fatalf("rekey changed a legacy slot's recorded path: %+v", got)
	}
	t.Setenv(KeyfileEnv, moved)
	if _, err := Open(vaultDir, "third"); err != nil {
		t.Fatalf("legacy slot lost after rekey: %v", err)
	}
}

// TestRekeyPathlessSlotStaysPathless: rekeying a path-less key-file slot
// reads the file through recognition and records no path afterwards.
func TestRekeyPathlessSlotStaysPathless(t *testing.T) {
	vaultDir, _, _ := keyfileVault(t)
	s, err := Open(vaultDir, "second")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Rekey("rotated"); err != nil {
		t.Fatal(err)
	}
	if got := keyfileSlot(t, vaultDir); got.Keyfile != "" || got.KeyfileID != crypto.Hash([]byte("0123456789abcdef0123456789abcdef")) {
		t.Fatalf("rekeyed slot = %+v, want path-less with the hash kept", got)
	}
	if _, err := Open(vaultDir, "rotated"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(vaultDir, "second"); err == nil {
		t.Fatal("old passphrase still opens the rekeyed slot")
	}
}

// TestKeyfileRecognizedInsideVault covers the search's second scope: the
// key file copied INTO the vault directory (e.g. the whole drive content
// reorganized) is found there when nothing sits beside it.
func TestKeyfileRecognizedInsideVault(t *testing.T) {
	home := t.TempDir()
	vaultDir := filepath.Join(home, "v.coffer")
	s, err := CreateFormat(vaultDir, "pass", weakParams(), crypto.CurrentFormatVersion)
	if err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(home, "coffer.key")
	if err := os.WriteFile(keyfile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSlot("second", keyfile); err != nil {
		t.Fatal(err)
	}
	// The key file moves into the vault directory; nothing is left beside it.
	if err := os.Rename(keyfile, filepath.Join(vaultDir, "coffer.key")); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(vaultDir, "second")
	if err != nil {
		t.Fatalf("key file inside the vault not recognized: %v", err)
	}
	if s2.OpenedSlotID() != 1 {
		t.Fatalf("opened slot %d, want the key-file slot", s2.OpenedSlotID())
	}
	if _, _, source, err := LocateKeyfile(vaultDir, keyfileSlot(t, vaultDir)); err != nil || source != KeyfileFromSearch {
		t.Fatalf("LocateKeyfile source = %v (%v), want the search", source, err)
	}
}

// TestMalformedKeyfileSlotNamesItself: a key-file slot with neither a
// path nor a hash cannot be served; the error says so instead of
// pretending a file is merely missing.
func TestMalformedKeyfileSlotNamesItself(t *testing.T) {
	vaultDir, _, _ := keyfileVault(t)
	rewriteSlot(t, vaultDir, func(sl *crypto.Slot) {
		if sl.Input == crypto.InputPassphraseKeyfile {
			sl.KeyfileID = ""
		}
	})
	_, err := Open(vaultDir, "second")
	if err == nil || !strings.Contains(err.Error(), "records neither a path nor a content id") {
		t.Fatalf("malformed slot not named: %v", err)
	}
}

// TestKeyfileEnvironmentRefusesNonRegularFile: the environment variable
// is read with the same hardening as a recorded path — a device, a
// FIFO, or a symlink named there is refused fast, never read forever.
func TestKeyfileEnvironmentRefusesNonRegularFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("/dev/zero and symlink semantics differ on Windows")
	}
	vaultDir, keyfile, _ := keyfileVault(t)
	slot := keyfileSlot(t, vaultDir)
	if err := os.Remove(keyfile); err != nil { // nothing matches next to the vault
		t.Fatal(err)
	}

	t.Setenv(KeyfileEnv, "/dev/zero")
	start := time.Now()
	_, _, _, err := LocateKeyfile(vaultDir, slot)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("device named by %s not refused: %v", KeyfileEnv, err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("lookup took %v — the device was read", elapsed)
	}

	// A symlink to the real key file is not followed either: the
	// variable must name the file itself.
	real := filepath.Join(t.TempDir(), "real.key")
	if err := os.WriteFile(real, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link.key")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv(KeyfileEnv, link)
	if _, _, _, err := LocateKeyfile(vaultDir, slot); err == nil {
		t.Fatalf("a symlink named by %s was followed", KeyfileEnv)
	}
	t.Setenv(KeyfileEnv, real)
	if _, path, source, err := LocateKeyfile(vaultDir, slot); err != nil || path != real || source != KeyfileFromEnv {
		t.Fatalf("the real file named by %s = %q %v %v", KeyfileEnv, path, source, err)
	}
}
