package e2e

// The binary-level CLI contracts: `check`'s exit-code promise (0/1/100,
// with 100 answered before any prompt) and the help feature's exit-code
// contract (usage errors 2; -h, the bare run, and the helper's bare run
// exit 0) — all stated in the shipped help text and the user guide, so
// they are pinned against the real process exit codes, not just
// in-process helpers.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	type exitcoder interface{ ExitCode() int }
	if ec, ok := err.(exitcoder); ok {
		return ec.ExitCode()
	}
	t.Fatalf("error without an exit code: %v", err)
	return -1
}

func TestCheckExitCodesEndToEnd(t *testing.T) {
	vaultDir := newVault(t)

	// Healthy vault with the right passphrase: 0.
	_, err := runGitcoffer(t, passphrase+"\n", "check", vaultDir)
	if exitCodeOf(t, err) != 0 {
		t.Fatalf("healthy check = %v, want exit 0", err)
	}

	// Wrong passphrase: 1, with the does-not-open summary.
	out, err := runGitcoffer(t, "wrong\n", "check", vaultDir)
	if code := exitCodeOf(t, err); code != 1 {
		t.Fatalf("wrong passphrase = exit %d, want 1 (out %s)", code, out)
	}
	if !strings.Contains(out, "does not open") {
		t.Fatalf("exit-1 output lacks the summary: %s", out)
	}

	// Missing vault: 100, answered BEFORE any passphrase prompt — an
	// empty stdin must not change the answer.
	out, err = runGitcoffer(t, "", "check", filepath.Join(t.TempDir(), "gone.coffer"))
	if code := exitCodeOf(t, err); code != 100 {
		t.Fatalf("missing vault = exit %d, want 100 (out %s)", code, out)
	}
	if strings.Contains(out, "Passphrase") {
		t.Fatalf("the 100-state prompted for a passphrase: %s", out)
	}

	// A real vault with no passphrase available: 1, and the message must
	// name the failed read, not a generic failure.
	out, err = runGitcoffer(t, "", "check", vaultDir)
	if code := exitCodeOf(t, err); code != 1 {
		t.Fatalf("no passphrase = exit %d, want 1 (out %s)", code, out)
	}
	if !strings.Contains(out, "could not read a passphrase") {
		t.Fatalf("unreadable-passphrase output lacks the explanation: %s", out)
	}

	// A fallback-served vault (damaged newest generation) warns on
	// stderr but still exits 0 — a recoverable vault must not read as
	// missing to a script. The fresh vault has one generation only, so
	// push first: a fallback needs an older generation to serve.
	pushSrc := newRepo(t, "checksrc")
	git(t, pushSrc, nil, "remote", "add", "origin", vaultURL(vaultDir))
	git(t, pushSrc, nil, "push", "-q", "-u", "origin", "main")
	gen := openVault(t, vaultDir).ManifestNum()
	path := filepath.Join(vaultDir, "manifest."+itoa(gen))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0x80
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = runGitcoffer(t, passphrase+"\n", "check", vaultDir)
	if code := exitCodeOf(t, err); code != 0 {
		t.Fatalf("fallback-served vault = exit %d, want 0 (out %s)", code, out)
	}
	if !strings.Contains(out, "warning") || !strings.Contains(out, "unreadable") {
		t.Fatalf("fallback warning missing: %s", out)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestHelpExitCodesEndToEnd(t *testing.T) {
	// -h exits 0 with the full help.
	out, err := runGitcoffer(t, "", "-h")
	if exitCodeOf(t, err) != 0 {
		t.Fatalf("-h = %v, want exit 0", err)
	}
	if !strings.Contains(out, "COMMANDS") {
		t.Fatalf("-h output lacks the command list: %s", out[:200])
	}
	// Bare invocation: the command list on STDOUT and exit 0. A package
	// validator runs each installed command with no arguments and routes
	// any non-zero exit to a human reviewer (winget's pipeline flagged
	// exactly this run on the 1.0.0 submission), so the bare run must
	// stay a success — on the success stream.
	stdout, stderr, err := runGitcofferSplit(t, "")
	if code := exitCodeOf(t, err); code != 0 {
		t.Fatalf("bare invocation = exit %d, want 0 (out %s)", code, stdout+stderr)
	}
	if !strings.Contains(stdout, "usage: gitcoffer <command>") || !strings.Contains(stdout, "gitcoffer help") {
		t.Fatalf("bare invocation does not print the command list on stdout: %q", stdout)
	}
	if stderr != "" {
		t.Fatalf("bare invocation wrote to stderr: %q", stderr)
	}
	// Unknown command: exit 2.
	_, err = runGitcoffer(t, "", "frobnicate")
	if code := exitCodeOf(t, err); code != 2 {
		t.Fatalf("unknown command = exit %d, want 2", code)
	}
	// An empty command word is an unknown command, not a bare run.
	_, err = runGitcoffer(t, "", "")
	if code := exitCodeOf(t, err); code != 2 {
		t.Fatalf("empty command word = exit %d, want 2", code)
	}
	// A missing subcommand stays a usage error.
	_, err = runGitcoffer(t, "", "key")
	if code := exitCodeOf(t, err); code != 2 {
		t.Fatalf("key without a subcommand = exit %d, want 2", code)
	}
	// A bad flag is a usage error too: exit 2, per the help text.
	_, err = runGitcoffer(t, "", "status", "--bogus")
	if code := exitCodeOf(t, err); code != 2 {
		t.Fatalf("bad flag = exit %d, want 2", code)
	}
}

// TestRemoteHelperBareRunExitsZero pins the second alias's bare run:
// the validator that checks gitcoffer also starts git-remote-coffer
// with no arguments, and flagged its exit 128 on the 1.0.0 submission.
// The note goes to stdout, names the command that manages vaults, and
// the process exits 0 without touching git or a vault.
func TestRemoteHelperBareRunExitsZero(t *testing.T) {
	cmd := exec.Command(filepath.Join(binDir, "git-remote-coffer"+exeExt()))
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if code := exitCodeOf(t, err); code != 0 {
		t.Fatalf("bare git-remote-coffer = exit %d, want 0 (out %q %q)", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"git-remote-coffer", "coffer::", "gitcoffer help"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("bare-run note lacks %q: %q", want, stdout.String())
		}
	}
	if stderr.Len() > 0 {
		t.Errorf("bare-run note went to stderr: %q", stderr.String())
	}
}

// runGitcofferSplit is runGitcoffer with stdout and stderr kept apart,
// so a test can pin which stream carries a message.
func runGitcofferSplit(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(binDir, "gitcoffer"+exeExt()), args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}
