package main

// Guard tests for the command↔documentation contract: every command the
// CLI implements must be listed in its usage text and mentioned in the
// user-facing docs, and the documented version output must match what the
// command actually prints. These exist because a `version` output drifted
// from the docs once — surface changes must fail here first.

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
)

// implementedCommands is the source of truth: every gitcoffer subcommand.
var implementedCommands = []string{
	"init", "status", "rekey", "key", "gc", "fsck", "check", "doctor",
	"move", "migrate", "backoff", "export-bundle", "version", "completion", "help",
}

func TestUsageListsEveryCommand(t *testing.T) {
	capture := func() string {
		old := os.Stderr
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stderr = w
		usage()
		w.Close()
		os.Stderr = old
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			sb.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return sb.String()
	}
	out := capture()
	for _, cmd := range implementedCommands {
		if !strings.Contains(out, "gitcoffer "+cmd) {
			t.Errorf("usage text does not list `gitcoffer %s`:\n%s", cmd, out)
		}
	}
}

func TestDocsMentionEveryCommand(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		return string(data)
	}
	readme := read("../../README.md")
	guide := read("../../docs/user-guide.md")
	arch := read("../../docs/architecture.md")
	agents := read("../../AGENTS.md")

	for _, cmd := range implementedCommands {
		// The guide is the complete reference; the README carries the
		// table too. Key is a prefix of key add/remove/list — match
		// "gitcoffer key" there.
		name := cmd
		if cmd == "key" {
			name = "key "
		}
		if !strings.Contains(guide, "gitcoffer "+name) {
			t.Errorf("docs/user-guide.md never mentions `gitcoffer %s`", cmd)
		}
		if !strings.Contains(readme, "gitcoffer "+name) {
			t.Errorf("README.md never mentions `gitcoffer %s`", cmd)
		}
		// The architecture table and the AGENTS CLI list are
		// kept-in-sync surfaces too (a command omitted there once
		// slipped through).
		if !strings.Contains(arch, "`"+cmd+"`") && !strings.Contains(arch, "gitcoffer "+name) {
			t.Errorf("docs/architecture.md never mentions `%s`", cmd)
		}
		if !strings.Contains(agents, cmd) {
			t.Errorf("AGENTS.md never mentions `%s`", cmd)
		}
	}
}

func TestVersionLineShape(t *testing.T) {
	// The version line is a single line starting with the binary name —
	// scripts and docs both depend on that shape.
	line := "gitcoffer " + versionString()
	if strings.Contains(line, "\n") || !strings.HasPrefix(line, "gitcoffer ") {
		t.Fatalf("version line malformed: %q", line)
	}
	// Source builds (no -ldflags stamp) must self-identify, not claim a
	// release version — that mismatch is exactly what docs promise not to
	// do.
	if version == "" && !strings.Contains(versionString(), "development build") {
		t.Fatalf("unstamped build claims a release version: %q", versionString())
	}
}

func TestDocsFreeOfRenameArtifacts(t *testing.T) {
	// Chained renames once produced "gitgitcoffer" and output lines still
	// prefixed "coffer" under a "gitcoffer" command. These guards pin the
	// whole class: no replacement artifacts, no mismatched console output,
	// and the project title matches the repository name.
	files := []string{"../../README.md", "../../docs/user-guide.md",
		"../../CHANGELOG.md", "../../AGENTS.md", "../../CONTRIBUTING.md",
		"../../SECURITY.md", "../../docs/architecture.md",
		"../../docs/development.md", "../../docs/support-matrix.md",
		"../../docs/threat-model.md", "../../docs/format-spec.md"}
	read := func(p string) string {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		return string(data)
	}
	for _, p := range files {
		text := read(p)
		for _, artifact := range []string{"gitgit", "coffercoffer", "gitt-", "git-gitcoffer"} {
			if strings.Contains(text, artifact) {
				t.Errorf("%s contains rename artifact %q", p, artifact)
			}
		}
		// Every console block that runs `gitcoffer version` must print a
		// line prefixed "gitcoffer " — never the old binary name.
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "coffer ") {
				t.Errorf("%s has an output line prefixed with the old binary name: %q", p, line)
			}
		}
	}
	// The README title is the project name.
	readme := read("../../README.md")
	if !strings.Contains(readme, "<h1 align=\"center\">GitCoffer</h1>") {
		t.Error("README title is not GitCoffer")
	}
}

func TestRenderVersion(t *testing.T) {
	cases := []struct {
		name                      string
		stamped, mainV, rev, date string
		dirty                     bool
		want                      string
	}{
		{"release stamp wins", "v1.0.0", "v1.0.0", "abc", "", false, "v1.0.0"},
		{"go install @tag", "", "v1.0.0-rc.1", "", "", false, "v1.0.0-rc.1"},
		{"repo build reports commit", "", "(devel)", "0123456789abcdef", "2026-01-01T00:00:00Z", false,
			"development build from commit 0123456789ab (2026-01-01T00:00:00Z)"},
		{"dirty marker", "", "(devel)", "0123456789abcdef", "", true,
			"development build from commit 0123456789ab (modified)"},
		{"context-free fallback", "", "", "", "", false, "development build"},
	}
	for _, tc := range cases {
		if got := renderVersion(tc.stamped, tc.mainV, tc.rev, tc.date, tc.dirty); got != tc.want {
			t.Errorf("%s: renderVersion = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSourceLink(t *testing.T) {
	cases := map[string]string{
		"v1.0.2":      sourceURL + "/tree/v1.0.2",
		"v1.0.0-rc.1": sourceURL + "/tree/v1.0.0-rc.1",
		"development build from commit 0123456789ab (2026-01-01T00:00:00Z)": sourceURL + "/commit/0123456789ab",
		"development build from commit 0123456789ab (modified)":             sourceURL + "/commit/0123456789ab",
		// `go install …@main` reports a pseudo-version; its anchor is the commit.
		"v1.0.2-0.20261220120000-0123456789ab": sourceURL + "/commit/0123456789ab",
		"development build":                    sourceURL,
	}
	for in, want := range cases {
		if got := sourceLink(in); got != want {
			t.Errorf("sourceLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVersionOutputStatesToolchainAndSource(t *testing.T) {
	// The text form is exactly two lines: the version line scripts
	// depend on, then the Go toolchain and the source location.
	info := versionInfoNow()
	out := captureStdout(t, func() {
		if err := versionCmd(nil); err != nil {
			t.Fatal(err)
		}
	})
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("version output is %d lines, want 2:\n%s", len(lines), out)
	}
	if lines[0] != "gitcoffer "+info.Version {
		t.Errorf("version line = %q, want %q", lines[0], "gitcoffer "+info.Version)
	}
	if want := "built with " + runtime.Version() + " — source: " + sourceLink(info.Version) +
		" (download it there to build gitcoffer yourself)"; lines[1] != want {
		t.Errorf("detail line = %q, want %q", lines[1], want)
	}
	// The JSON form carries the same three facts as fields.
	js := captureStdout(t, func() {
		if err := versionCmd([]string{"--json"}); err != nil {
			t.Fatal(err)
		}
	})
	var got versionInfo
	if err := json.Unmarshal([]byte(js), &got); err != nil {
		t.Fatalf("version --json = %q: %v", js, err)
	}
	if got != info {
		t.Errorf("version --json = %+v, want %+v", got, info)
	}
	if !strings.HasPrefix(got.Source, sourceURL) || !strings.HasPrefix(got.GoVersion, "go1.") {
		t.Errorf("JSON fields malformed: %+v", got)
	}
}

func captureCompletion(t *testing.T, shell string) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Same discipline as captureStdout: drain while f runs (script text
	// can exceed small pipe buffers), and restore via defer so a t.Fatal
	// inside f cannot break the package's stdout for later tests.
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 8192)
		var sb strings.Builder
		for {
			n, err := r.Read(buf)
			sb.Write(buf[:n])
			if err != nil {
				done <- sb.String()
				return
			}
		}
	}()
	defer func() {
		os.Stdout = old
		w.Close() // EOF for the drain goroutine if the command exits via t.Fatal
	}()
	err = completionCmd([]string{shell})
	w.Close() // EOF for the drain goroutine on the normal path
	out := <-done
	r.Close()
	os.Stdout = old
	if err != nil {
		t.Fatalf("completion %s: %v", shell, err)
	}
	return out
}

func captureCompletionErr(t *testing.T, shell string) (string, error) {
	t.Helper()
	var sb strings.Builder
	err := completionCmd([]string{shell})
	return sb.String(), err
}

func TestCompletionCoversEveryCommand(t *testing.T) {
	for shell, want := range map[string]string{
		"bash":       "init status rekey key gc fsck doctor check move migrate backoff export-bundle version",
		"zsh":        "'init:create",
		"fish":       "complete -c gitcoffer -n '__fish_use_subcommand' -a init",
		"powershell": "'init','status'",
	} {
		out := captureCompletion(t, shell)
		if !strings.Contains(out, want) {
			t.Errorf("%s completion lacks %q:\n%s", shell, want, out)
		}
		// Every shell's script must offer every implemented command,
		// not just the anchor shape above (a command added to one
		// script but missed in another fails here).
		for _, cmd := range implementedCommands {
			if !strings.Contains(out, cmd) {
				t.Errorf("%s completion lacks command %q", shell, cmd)
			}
		}
	}
	if _, err := captureCompletionErr(t, "tcsh"); err == nil {
		t.Error("unknown shell accepted")
	}
}

func TestFatMediaClassification(t *testing.T) {
	for name, want := range map[string]bool{
		// FAT family: the 4 GiB single-file cap matters.
		"vfat": true, "msdos": true, "fat": true, "fat12": true,
		"fat16": true, "fat32": true,
		// Everything else, including spellings Windows reports.
		"exfat": false, "ntfs": false, "ntfs3": false, "refs": false,
		"ext4": false, "btrfs": false, "tmpfs": false, "xfs": false,
		"apfs": false, "cifs": false, "unknown": false, "": false,
	} {
		if got := fatMedia(name); got != want {
			t.Errorf("fatMedia(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestZshCompletionWorksWithoutCompinit(t *testing.T) {
	// Stock macOS zsh never runs compinit on its own: the eval'd script
	// must load the completion system before registering, or every
	// shell start prints "command not found: compdef".
	out := captureCompletion(t, "zsh")
	for _, want := range []string{"funcstack[1]", "compinit", "compdef _gitcoffer gitcoffer"} {
		if !strings.Contains(out, want) {
			t.Errorf("zsh completion lacks %q", want)
		}
	}
}

// TestDocsVersionBlockMatchesOutput pins the console blocks that show
// `gitcoffer version`: the README's and the guide's must equal what a
// release-stamped build prints — the version line, then the toolchain
// and source line. The toolchain string comes from go.mod, so a bump
// without a documentation update fails here, where a reader would
// otherwise be the first to notice.
func TestDocsVersionBlockMatchesOutput(t *testing.T) {
	gomod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if toolchain := "toolchain " + runtime.Version() + "\n"; !strings.Contains(string(gomod), toolchain) {
		t.Errorf("this test ran on %s, but go.mod does not pin it (%q not found) — run the suite with go.mod's toolchain", runtime.Version(), toolchain)
	}
	saved := version
	version = "v1.0.2"
	defer func() { version = saved }()
	out := captureStdout(t, func() {
		if err := versionCmd(nil); err != nil {
			t.Fatal(err)
		}
	})
	want := "$ gitcoffer version\n" + out
	for _, doc := range []string{"../../README.md", "../../docs/user-guide.md"} {
		data, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s does not show what `gitcoffer version` prints; want exactly:\n%s", doc, want)
		}
	}
}

// TestDocsMentionEveryFlag guards the flag surface the way
// TestDocsMentionEveryCommand guards the command surface: every flag
// the CLI defines must appear in the README and the user guide, so a
// flag added to one place but not the docs fails here.
func TestDocsMentionEveryFlag(t *testing.T) {
	readme := readRepoFile(t, "../../README.md")
	guide := readRepoFile(t, "../../docs/user-guide.md")
	for _, flag := range []string{"-keyfile", "-kdf", "-yes", "--prune", "--repack", "--json"} {
		for name, text := range map[string]string{"README.md": readme, "docs/user-guide.md": guide} {
			if !strings.Contains(text, flag) {
				t.Errorf("%s never mentions the flag %q", name, flag)
			}
		}
	}
}

// readRepoFile is the docs-reader shared by the guard tests.
func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}
