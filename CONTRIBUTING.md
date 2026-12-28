# Contributing

Thank you for looking. This is a small tool with one maintainer; small, focused changes are the easiest to review.

## Ways to take part

- **Get it:** see [Install in the README](README.md#install).
- **Report a bug or ask for a feature:** open an issue at <https://github.com/zystem/kubectl-helm-failed/issues>.
  Say the version (`kubectl helm-failed version`), what you ran, what you saw, and what you expected.
  The issue list is public and searchable; it is the archive of reports and answers.
- **Report a vulnerability:** not in a public issue. See [SECURITY.md](SECURITY.md).
- **Change the code or the docs:** open a pull request (below).

## The contribution process

1. Open an issue first for anything bigger than a small fix, so the idea can be agreed before you spend time.
2. Fork, make a branch from `main`, make the change.
3. Open a pull request against `main`. Every change goes through a pull request; `main` is protected by a
   ruleset. The checks `test` and `go-checks / govulncheck` must pass (also `go-checks / golangci-lint`, `fuzz / tools/fuzz.py`, `dco / Signed-off-by`). The maintainer merges with squash.
4. Be ready to change the pull request after review.

## What an acceptable contribution looks like

- **Small and focused:** one change, one pull request.
- **Tested:** see the test policy below.
- **Documented:** a new flag, message or behaviour has its line in the README (and in the changelog) in the same change.
- **Honest about what was run:** the pull request says what you ran and what you did not.
- **No private names:** no real cluster, host or registry names in code, docs, tests or examples; use neutral ones.
- **Scope:** the tool repairs one failure only, a changed size in a StatefulSet's `volumeClaimTemplates`.
  Other immutable fields are shown as "not fixable" on purpose (see [ROADMAP.md](ROADMAP.md)).

## Sign-off (Developer Certificate of Origin)

Every commit must carry a `Signed-off-by: Your Name <your@email>` line, with the e-mail of the commit's author. It says
that you have the right to submit the change under the project's MIT license, as in the
[Developer Certificate of Origin](https://developercertificate.org/). Add it with `git commit -s`. The check `dco`
fails a pull request that has a commit without it (the shared workflow `dco.yml` of `zystem/ci`); commits of bots are skipped, and the
maintainer's web merge adds its own sign-off. To fix a missed one: `git commit --amend -s` or
`git rebase --signoff main`, then push again.

## Coding standard

Go, formatted with `gofmt` and checked by `go vet` and `staticcheck`; all run in CI and a finding fails the build
(`tools/check_gofmt.py`). Follow [Effective Go](https://go.dev/doc/effective_go) and the
[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments). Scripts are Python (standard library only) or
Go, never shell logic.

## Test policy

- **New functionality comes with tests** in the same pull request. A change without tests for the new behaviour is
  not merged.
- **A fixed bug comes with a regression test** that fails without the fix.
- Code that reads untrusted input (the Helm release record, the manifest in it) has a fuzz target; a crash found by
  fuzzing becomes a saved input in `testdata/fuzz`.
- Statement coverage must stay at or above 80 percent (checked in CI by `tools/check_coverage.py`).
- Test results are written as JUnit XML and read by `tools/check_junit.py`.

## Build and test on your machine

You need Go (the version in `go.mod`) and Python 3.

```bash
go build ./...
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
J=$(mktemp -d)/junit.xml
go run gotest.tools/gotestsum@v1.13.0 --junitfile "$J" -- -coverprofile="$(dirname "$J")/cover.out" ./...
python3 -I tools/check_junit.py "$J"
python3 -I tools/check_coverage.py "$(dirname "$J")/cover.out" 80
D=$(dirname "$J")
python3 -I tools/fuzz.py --seconds 90 --corpus "$D/corpus" --crashes "$D/crashes" --junit "$D/fuzz.xml"
```

A plain `go build` keeps the debugging information. Only the release binaries are built with `-s -w`
(`tools/release.py`), as the build command in the README shows.

## Conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Releasing

Anyone with write access can make a release:

1. A pull request dates the top entry of `CHANGELOG.md` (`## X.Y.Z - YYYY-MM-DD`); the release notes are this file.
2. After it is merged, update `main`, then make an annotated tag on the merge commit and push it:
   `git tag -s vX.Y.Z -m "vX.Y.Z"`, check it with `git tag -v vX.Y.Z`, then `git push origin vX.Y.Z`. The tag is signed
   with an SSH key (`git config gpg.format ssh`, `git config user.signingkey <public key file>`); the key and the check
   for readers are in [SECURITY.md](SECURITY.md). (v0.1.0 and v0.1.1 are annotated, not signed; v0.1.2 is the first signed tag.)
3. The workflow `release.yml` builds the archives twice from a clean tree and compares them, makes the deb, rpm and
   AppImage from the binaries in the archives (`tools/packages.py`, which calls `tools/package.py` of `zystem/ci` at the
   same commit as the shared workflow; each package is made twice and the two runs must be the same bytes), then calls the shared
   workflow `release-program.yml` of `zystem/ci` (pinned by commit hash). It makes a signed provenance attestation for
   each file (bundle `<file>.intoto.jsonl`), an SPDX SBOM of the source, and `SHA256SUMS` signed with cosign
   (`SHA256SUMS.sigstore.json`), verifies all of it, and creates the release. It made v0.1.2 (run on 2026-12-26);
   the checks after it are in [docs/security.md](docs/security.md).
4. Check one download with
   `gh attestation verify <file> --repo zystem/kubectl-helm-failed --signer-workflow zystem/ci/.github/workflows/release-program.yml`.

