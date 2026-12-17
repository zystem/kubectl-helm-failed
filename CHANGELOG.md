# Changelog

## 0.1.1 (not released yet)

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
