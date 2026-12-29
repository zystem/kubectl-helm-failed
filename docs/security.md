# Security: what to expect, and why we think it holds

(Explanation page. To report a vulnerability, see [SECURITY.md](../SECURITY.md).)

## Attack surface

Everything the program reads or does, with its trust level:

| Surface | Trust | Handling |
|---|---|---|
| Command line flags and arguments | the user | parsed by the standard `flag` package; `namespace/release` is split and checked |
| Kubeconfig and the TLS connection to the API server | the user | loaded by `client-go`; certificate checking is not turned off by the tool |
| Helm release records (Secrets, base64, gzip, JSON) | untrusted: anyone who can write Secrets in the namespace | size-limited decode, errors returned, fuzzed (`FuzzDecode`) |
| The manifest inside the record (YAML/JSON) | untrusted | parsed with the Kubernetes decoder, only the one StatefulSet named in the error is used, fuzzed (`FuzzManifestStatefulSet`) |
| The error text of Helm | untrusted | used for a hint; shortened without cutting characters (`FuzzShort`); never used to decide |
| Live cluster objects | the cluster | compared field by field with the manifest before any change |
| The backup file (write) | local | created with `O_EXCL`, mode 0600, in a 0700 directory |
| `fzf` (optional) | local program | started with a fixed argument list, no shell |
| Release files | public | built reproducibly, attested, verifiable |

The critical code path is `fix.Build` (decides if anything may be changed) followed by `fix.Execute`
(PVC patch, delete with orphan, create); the threats against it are in the assurance case below.

## Security requirements: what you can and cannot expect

You can expect that:

1. **The tool acts with your kubeconfig's permissions and no more.** It has no credentials of its own and does not
   widen what you can do.
2. **Nothing leaves your machine except calls to the Kubernetes API server of the chosen context.** No telemetry,
   no other network access. TLS to the API server is checked by `client-go` as your kubeconfig says (it is not turned off
   by the tool).
3. **It changes nothing until you confirm** (`--yes` skips only the question), and `--list` and `--dry-run` never
   change anything.
4. **It changes only what it showed in the plan:** the PVCs named, then the one StatefulSet, deleted with
   `--cascade=orphan` and created again. Pods and volumes are not deleted.
5. **It refuses** a release that needs more than a size change, a PVC that cannot be expanded, and never makes a
   volume smaller.
6. **A backup of the live StatefulSet is written before the delete**, mode 0600, in a directory of mode 0700.
7. **Releases are signed:** each archive has a GitHub build attestation that `gh attestation verify` checks.

You cannot expect that:

- It protects you from someone who can already write Secrets in the namespace: it is not an authorization
  boundary. A forged release record can only make the tool propose a different size or a refusal, which you see in
  the plan; it cannot make it touch another object.
- The backup file is encrypted. It is a StatefulSet spec (it can contain environment values, not Secret contents);
  protect the directory like any file of yours.
- Data is safe against failure of the storage driver during an online expansion, or against a crash between the
  delete and the create (see "If something fails" in the README): the backup and the command to restore are printed.

## Permissions the tool needs

| Resource | Verbs |
|---|---|
| `secrets` (Helm release records, label `owner=helm`) | list |
| `statefulsets` | get, delete, create |
| `persistentvolumeclaims` | list, get, patch |
| `storageclasses` | get |

`--list` and `--dry-run` need only the reading verbs. Use `-n` to limit the namespace.

## Secure design principles, as applied

| Principle | In this tool |
|---|---|
| Least privilege | the table above; no extra API calls; no cluster-wide writes |
| Fail-safe defaults | refuses unless every check passes; "not fixable" is the default for anything unknown |
| Complete mediation | one confirmation before any change; every step re-reads the live object |
| Economy of mechanism | one small flow, standard `client-go`, no shell, no `exec` of other programs (except the optional `fzf`, started with a fixed argument list) |
| Open design | the code, the tests and this document are public |
| Psychological acceptability | the plan is printed, `--dry-run` exists, errors say what to do |
| Defense in depth | the plan check, the confirmation, the backup, the orphan delete |

## Assurance case

**Claim:** the tool does not change cluster objects other than the ones in the plan the user confirmed, and it does not
lose the StatefulSet definition.

| Threat | Why it does not break the claim | Evidence |
|---|---|---|
| Hostile or corrupt release record (decode bomb, malformed JSON/YAML) | decode is size-limited (64 MiB), errors are returned, the record is only parsed, never executed | `internal/helmrel`, fuzz targets `FuzzDecode`, `FuzzManifestStatefulSet` |
| Forged record names another object | the tool reads only the StatefulSet named in the error and compares it with the live object; any other difference is a refusal | `TestBuildRefusals`, `TestRefusalIsTyped` |
| Wrong match of PVCs | PVCs are found by the StatefulSet's selector and the exact name `<template>-<sts>-<ordinal>` | `TestBuildPlan` |
| Delete without a way back | the backup is written (and checked for errors) before the delete; a failed create prints the path and command | `TestExecute`, `TestExecuteCreateFailsAfterDelete` |
| PVC does not grow | the wait times out before anything destructive happens | `TestExecuteTimesOutWhenPVCDoesNotGrow` |
| Tampered release file | archives are built reproducibly and attested; verification is documented | `tools/release.py`, `.github/workflows/release.yml` |
| Known-vulnerable dependency | `govulncheck` on every change and weekly, Dependabot, CodeQL | workflows `go-checks` (shared, `zystem/ci`), `codeql`, `dependabot.yml` |

The gaps are the ones in "You cannot expect": the storage driver, a crash in the middle of a repair, and an attacker
who already controls the namespace.

## How releases are signed

Pushing a tag `vX.Y.Z` runs `.github/workflows/release.yml`: it builds the archives from a clean tree twice and
compares them, and calls the shared workflow `release-program.yml` of `zystem/ci` (pinned by commit hash). That workflow
makes a signed build provenance attestation for each archive, each CycloneDX SBOM and the krew manifest (one bundle per
file, `<file>.intoto.jsonl`), an SPDX SBOM of the source with its attestation, and one `SHA256SUMS` signed with cosign
(`SHA256SUMS.sigstore.json`); it verifies all of it and creates the GitHub release. The signer of the attestations is
that shared workflow. To check a download:

```bash
gh attestation verify kubectl-helm_failed_v0.1.3_linux_amd64.tar.gz --repo zystem/kubectl-helm-failed \
  --signer-workflow zystem/ci/.github/workflows/release-program.yml
```

Run on 2026-12-29 for v0.1.3 (same result as for v0.1.2 on 2026-12-26), a release made by the shared workflow, the first release made by the shared workflow: the command above, with `--signer-workflow`,
passed on `kubectl-helm_failed_v0.1.2_linux_amd64.tar.gz`, and the SHA-256 of the file is the one in `SHA256SUMS`. Not run:
the same check on the other archives and on the SBOM files, and the cosign check of `SHA256SUMS.sigstore.json`. v0.1.0 and
v0.1.1 were made by the earlier workflow of this repository, which attested with its own identity; the plain
`gh attestation verify ... --repo` works on those.

Each archive has a CycloneDX software bill of materials (`*.sbom.cdx.json`: the Go version and every module the binary is
built from, with versions and `go.sum` hashes), made by `tools/release.py` the same way on every build and attested like
the archives.

The level is SLSA Build L2 (the files are built by this repository's own job); L3 was not checked.

## Policies

### Secrets and credentials

The project has no long-lived secrets: no tokens, keys or passwords are stored in the repository or in the repository's
Secrets. Workflows use the short-lived `GITHUB_TOKEN` with the least permissions per job, and releases are signed
keylessly (GitHub's OIDC identity of the workflow). Nothing needs rotating. If a secret is ever needed it is a
repository Secret, scoped to one workflow, rotated at least every 90 days and at once on suspicion of a leak; it is
never printed or passed on a command line. GitHub secret scanning with push protection is on.

### Dependencies: how they are selected, obtained and tracked

- **Selected:** only well-known libraries that the task needs: `client-go`, `apimachinery`, `api` (Kubernetes) and
  `sigs.k8s.io/yaml`. A new dependency needs a reason in the pull request; the license must be OSI-approved.
- **Obtained:** by the Go module tooling from the module proxy, with `go.sum` hashes; the build uses `-trimpath`
  and the module cache, nothing is downloaded by scripts.
- **Tracked:** `go.mod` and `go.sum` list them all; Dependabot opens updates weekly for Go modules and GitHub Actions
  (Actions are pinned by commit hash); `govulncheck` runs on every change and weekly.

### Vulnerabilities in dependencies (software composition analysis)

- **Threshold:** any known vulnerability that the code reaches (`govulncheck` reports it) must be fixed, whatever its
  severity; a vulnerability that the code does not call is fixed by the next update and is not a release blocker.
- **Enforcement:** the `go-checks / govulncheck` check (shared workflow of `zystem/ci`) is required for every change to `main` and a finding fails it. A release is
  built only from a commit whose checks passed. Malicious or unexpected dependencies show up as changes in `go.mod` and
  `go.sum` in the pull request, which Dependabot and the maintainer review.
- **Licenses:** only OSI-approved licenses (permissive or weak copyleft) are accepted for dependencies.

### Weaknesses found by static analysis (SAST)

- **Threshold:** any finding of CodeQL (default Go queries) at any level, `go vet` or `staticcheck` must be fixed
  before merge. A finding is suppressed only by a documented dismissal in code scanning with the reason (false
  positive), recorded in the pull request.
- **Enforcement:** `go vet`, `gofmt` and `staticcheck` run in the required check `test`; CodeQL runs on every pull
  request and on `main`; a failing required check blocks the merge.
