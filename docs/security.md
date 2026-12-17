# Security: what to expect, and why we think it holds

(Explanation page. To report a vulnerability, see [SECURITY.md](../SECURITY.md).)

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
| Known-vulnerable dependency | `govulncheck` on every change and weekly, Dependabot, CodeQL | workflows `govulncheck`, `codeql`, `dependabot.yml` |

The gaps are the ones in "You cannot expect": the storage driver, a crash in the middle of a repair, and an attacker
who already controls the namespace.

## How releases are signed

Pushing a tag `vX.Y.Z` runs `.github/workflows/release.yml`: it builds the archives from a clean tree twice and
compares them, makes a signed build provenance attestation (`actions/attest-build-provenance`), verifies it for each
archive, and creates the GitHub release with the archives, `sha256sums.txt`, the krew manifest and the attestation
bundle. To check a download:

```bash
gh attestation verify kubectl-helm_failed_v0.1.0_linux_amd64.tar.gz --repo zystem/kubectl-helm-failed
```

The level is SLSA Build L2 at most; L3 was not checked.
