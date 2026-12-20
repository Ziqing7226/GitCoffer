// Command git-remote-coffer is the GitCoffer remote helper: git invokes it for
// coffer::<path> URLs and speaks the remote-helper protocol over stdio.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Ziqing7226/GitCoffer/internal/proto"
)

// bareRunNote is what the helper prints when it is started with no
// arguments. Git always passes a URL, so only a curious user — or a
// package validator that runs every installed command bare and routes
// any non-zero exit to a human reviewer (winget's pipeline does) — gets
// here; both are answered with an explanation and exit 0.
const bareRunNote = "git-remote-coffer is the GitCoffer remote helper: git starts it by itself for coffer::<vault-directory> URLs, so there is nothing to run by hand.\n" +
	"Manage vaults with the gitcoffer command — `gitcoffer help` explains every one.\n"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stdout, bareRunNote)
		return
	}
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Fprintln(os.Stderr, "git-remote-coffer: git executable not found on PATH — Coffer drives git's plumbing commands; install git and retry")
		os.Exit(128)
	}
	// The last argument is always the URL/address: either a configured
	// remote's URL ("coffer::<path>") or, when the URL was given directly
	// on the command line, the bare <path> itself.
	addr := os.Args[len(os.Args)-1]
	vaultDir := strings.TrimPrefix(addr, "coffer::")
	if vaultDir == "" {
		fmt.Fprintln(os.Stderr, "git-remote-coffer: empty vault path in URL")
		os.Exit(128)
	}

	if err := proto.Run(vaultDir, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "git-remote-coffer: %v\n", err)
		os.Exit(128)
	}
}
