# Changelog

## 0.1.3 - 2026-12-28

- Each release carries a deb, an rpm and an AppImage for linux amd64 and arm64, made from the same binary as the
  archive (see "Install from a package" in the README). The deb and the rpm were made and installed by hand on a test
  build; the AppImage and the arm64 packages were not run before this release.
- A second maintainer's public key can sign release tags (`docs/allowed_signers`).
- The shared workflows are called at `zystem/ci` v0.1.3. The weekly long fuzz run is on the maintainer's CiNim.
- No change in what the plugin does.

## 0.1.2 - 2026-12-25

- Release files are now built and signed by the shared release workflow of `zystem/ci`: a signed provenance attestation
  for each file (`<file>.intoto.jsonl`), one signed `SHA256SUMS` (replaces `sha256sums.txt`), an SPDX SBOM of the source
  next to the CycloneDX one of each archive. The tag is signed with an SSH key. Verify with
  `gh attestation verify <file> --repo zystem/kubectl-helm-failed --signer-workflow zystem/ci/.github/workflows/release-program.yml`.
- Built with Go 1.27.5 and `k8s.io/client-go` 0.38.0 (fixes called vulnerabilities of the Go standard library found by
  `govulncheck`). No change in what the plugin does.
- Fuzzing: one script (`tools/fuzz.py`) for every run; the long run moved to the maintainer's Buildbot.

## 0.1.1 - 2026-12-17

- Release archives now come with a software bill of materials (CycloneDX 1.5, one file per archive, attested like the
  archives).
- Every commit needs a `Signed-off-by` line (Developer Certificate of Origin); checked in CI.
- Fixed: the one-line form of an error could cut a character in two (found by fuzzing).
- Static check (`staticcheck`) and CodeQL in CI; no user-visible change in behaviour.

## 0.1.0

First release.

- Lists Helm releases whose newest revision is `failed` because Kubernetes refused to patch a StatefulSet,
  and marks each one **fixable** or **not fixable**.
- Repairs the fixable ones (only a size change in `volumeClaimTemplates`): expands the PVCs online, saves the
  live StatefulSet to a backup file, recreates it with `--cascade=orphan`. Pods and data stay.
- A release that needs a change of another immutable field (`serviceName`, `selector`, `podManagementPolicy`,
  name, access modes, storage class or number of volume templates) is only shown, never changed.
- Flags: `--list`, `--dry-run`, `--yes`, `-v`, `-n`, `--kubeconfig`, `--context`, `--backup-dir`, `--timeout`,
  `--no-wait-ready`.

Run on a real cluster: the repair, `--list`, a refused release. Not run: the fzf menu, a PVC in Pending,
a StorageClass without expansion (unit tests only).
