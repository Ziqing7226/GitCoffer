# Packaging manifests

Store manifests for the stable 1.0.0 release — all three are live. The
Homebrew tap and the scoop bucket are the publisher's own repositories;
the winget submission is the three-file split structure (the community
repository's validation rejects singleton manifests for new-package
submissions) and merged on 2026-12-17. The `sha256`/`hash` fields are
filled from that release's `checksums.txt` (verified against the
downloaded archives).

| Store | Manifest | Where it lives |
|---|---|---|
| Homebrew | [homebrew/gitcoffer.rb](homebrew/gitcoffer.rb) | [Ziqing7226/homebrew-gitcoffer](https://github.com/Ziqing7226/homebrew-gitcoffer) — the tap behind `brew tap Ziqing7226/gitcoffer` |
| scoop | [scoop/gitcoffer.json](scoop/gitcoffer.json) | [Ziqing7226/scoop-bucket](https://github.com/Ziqing7226/scoop-bucket) — a personal bucket |
| winget | [winget/manifests/](winget/manifests/) (three-file split: version, installer, defaultLocale) | [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs), `manifests/z/Ziqing7226/GitCoffer/1.0.0/` — merged in [PR #450948](https://github.com/microsoft/winget-pkgs/pull/450948) |

Users can also install from the [release archives](https://github.com/Ziqing7226/GitCoffer/releases),
with `go install github.com/Ziqing7226/GitCoffer/cmd/{gitcoffer,git-remote-coffer}@<tag>`, or with the
one-step installers (`scripts/install.sh`, `scripts/install.ps1`).

A new release repeats the loop: fill the hashes from the new
`checksums.txt`, update the tap and the bucket, and open a new winget
PR.

One winget check is on the binaries, not the manifest. After installing,
its validation pipeline starts every portable alias (`gitcoffer` and
`git-remote-coffer`) with no arguments and raises
`Validation-Executable-Error` for any non-zero exit — which a moderator
must then review by hand. The 1.0.0 submission went through that for
exit codes 2 and 128. Since 1.0.2 both commands exit 0 on a bare run
(`gitcoffer` prints the command list, `git-remote-coffer` a note on what
it is); keep that behavior in the two entry points.

`docs/assets/logo-badge.png` is the repository's social-avatar image
(set it under GitHub → Settings → General); it is deliberately not
embedded in any page.
