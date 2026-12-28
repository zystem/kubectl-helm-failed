# kubectl helm-failed

[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/18311/badge)](https://www.bestpractices.dev/projects/18311)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/zystem/kubectl-helm-failed/badge)](https://scorecard.dev/viewer/?uri=github.com/zystem/kubectl-helm-failed)

A kubectl plugin that repairs a Helm release that failed because Kubernetes refused to patch a
StatefulSet after you made a volume bigger in `volumeClaimTemplates`.

## The problem

Kubernetes forbids changing `volumeClaimTemplates` of a live StatefulSet. When a chart upgrade
raises the size (for example 40Gi to 60Gi), `helm upgrade` fails:

```
cannot patch "logs-server" with kind StatefulSet: ... updates to statefulset spec for fields
other than 'replicas', 'ordinals', 'template', ... are forbidden
```

The API rejects the whole patch, so the live StatefulSet is unchanged and only the Helm revision is
`failed`. The usual hand fix is: expand the PVCs, delete the StatefulSet with `--cascade=orphan`,
create it again with the new size. This plugin does exactly that, with checks and a backup.

## When to use it, and when not

Use it when the newest revision of a release is `failed` with the refused StatefulSet patch above,
and only the **size** in `volumeClaimTemplates` differs.

The plugin repairs **one kind of failure only**: the size in `volumeClaimTemplates`. Kubernetes forbids
changing other fields of a live StatefulSet too (`selector`, `serviceName`, `podManagementPolicy`, the
name, access modes, storage class or number of volume templates). Those need a decision of a person.
The plugin compares the live StatefulSet with the manifest of the failed revision and marks each failed
release as **fixable** or **not fixable** (with the fields that differ). A not fixable release is only shown,
never changed.

Do not use it when:
- the failure is something else (an image that cannot be pulled, a timeout). It is listed as not fixable.
- the new manifest differs in any immutable field other than the size. It is listed as not fixable, with the field names.
- the StorageClass has `allowVolumeExpansion` off, or a PVC has no class, or a PVC is not `Bound`. It refuses.
- you want to make a volume smaller. Kubernetes cannot; a PVC that is already larger is only noted.

## How it works

```
Secrets owner=helm,status=failed  ->  newest revision per release  ->  menu (fzf or numbered)
        ->  plan  ->  y/N  ->  1. expand PVCs (wait for status.capacity)
                              2. save the LIVE StatefulSet to a backup file (mode 0600)
                              3. delete it with --cascade=orphan (Pods and PVCs stay)
                              4. create it again with the new sizes (it takes the Pods back)
```

The backup is taken from the live object, not from the manifest in the Helm record: the live one has
the `meta.helm.sh/*` annotations and the `app.kubernetes.io/managed-by` label that Helm needs to accept
it as its own. Only the sizes change. After the repair, run your deploy (`helm upgrade`, `helmfile
apply`) again: there is no diff left and the release becomes `deployed`. The plugin cannot do this
step, because your values live in your deploy tool.

## Install

| Way | Status |
|---|---|
| krew: `kubectl krew install --manifest-url=https://github.com/zystem/kubectl-helm-failed/releases/download/v0.1.0/helm-failed.yaml` | the manifest is a release file; installed from this URL on 2026-12-17 |
| krew index (`kubectl krew install helm-failed`) | not yet: the plugin is not submitted to the krew index |
| archive from the GitHub release (linux and macOS, amd64 and arm64), put `kubectl-helm_failed` on `PATH` | the release carries signed provenance; `gh attestation verify` passed on `linux_amd64` on 2026-12-17 |
| `go install github.com/zystem/kubectl-helm-failed/cmd/kubectl-helm_failed@v0.1.0` | works with Go 1.26 |
| deb, rpm or AppImage from the GitHub release (linux amd64 and arm64) | planned for the release after 0.1.2, see "Install from a package"; not released yet |

Check an archive before you use it (needs `gh`):

```bash
gh attestation verify kubectl-helm_failed_v0.1.0_linux_amd64.tar.gz --repo zystem/kubectl-helm-failed
```

For releases made after 0.1.1 add `--signer-workflow zystem/ci/.github/workflows/release-program.yml` (the signer is the shared workflow; v0.1.2 is the first such release, checked on `linux_amd64` on 2026-12-26).

Each archive has a software bill of materials next to it (`<archive name without .tar.gz>.sbom.cdx.json`, CycloneDX, from release 0.1.1), attested the same way. Every archive and every SBOM has its own bundle next to it, `<file>.intoto.jsonl` (from release 0.1.2; the release 0.1.1 has one combined `kubectl-helm_failed.intoto.jsonl`). From 0.1.2 the checksum file is `SHA256SUMS`, signed with cosign (`SHA256SUMS.sigstore.json`), instead of `sha256sums.txt`..
The attestation is GitHub's signed build provenance (SLSA Build L2 at most; L3 was not checked).
Two builds of the same commit give the same archives (checked in CI).

kubectl finds the binary `kubectl-helm_failed` and runs it as `kubectl helm-failed`.

### Install from a package

From the release after 0.1.2 each release is meant to carry, for linux amd64 and arm64, a deb, an rpm and an AppImage
(`kubectl-helm-failed_<version>_<arch>.deb`, `kubectl-helm-failed-<version>-1.<arch>.rpm`,
`kubectl-helm-failed-<version>-<x86_64 or aarch64>.AppImage`). They hold the same binary as the archive, and each has its
provenance bundle and a line in the signed `SHA256SUMS`. Download one, check it as above, then:

```bash
sudo dpkg -i kubectl-helm-failed_<version>_amd64.deb
sudo rpm -i kubectl-helm-failed-<version>-1.x86_64.rpm
```

Both put the binary at `/usr/bin/kubectl-helm_failed`, where kubectl finds it (`kubectl helm-failed version`). The
AppImage is one file: `chmod +x` it and run it, or copy it to a folder on `PATH` under the name `kubectl-helm_failed`,
so that kubectl finds it as a plugin.

Not run: nothing of this is in a release yet. Made by hand on 2026-12-28 from the archives of a test build: the deb and
the rpm (each twice, the same bytes), `dpkg -i` in an Ubuntu 24.04 container and `rpm -i` in a Fedora 42 container,
then `kubectl-helm_failed version` ran. The AppImage was **not** made on this machine (a handler for AppImages on the
host stops `appimagetool`); the first release run on GitHub is its first run. The arm64 packages and `apt` or `dnf`
repositories are not run (there is no repository: a package is a file you download).

## Try it

Start with a dry run, which changes nothing:

```bash
kubectl helm-failed --dry-run
```

With one failed release it prints a plan like this (output of the plan code, from the unit tests;
the real runs on a test cluster are listed at the end):

```
Release monitoring/logs, revision 4 is failed:
  Upgrade "logs" failed: cannot patch "logs-server" with kind StatefulSet: Forbidden

StatefulSet monitoring/logs-server
  template data                 40Gi -> 60Gi

Steps:
  1. expand PVC data-logs-server-0: 40Gi -> 60Gi (online, the Pod keeps running)
  2. save the StatefulSet to a backup file
  3. delete the StatefulSet with --cascade=orphan (the Pods and PVCs stay)
  4. create it again from the backup with the new sizes (it takes the Pods back)
```

Then run it for real (it asks `Do it? [y/N]`; `--yes` skips the question):

```bash
kubectl helm-failed monitoring/logs
```

`--list` shows every failed release and whether the plugin can repair it (output from a real run on a
test cluster, 2026-12-16; the long second line is cut here):

```
helmfail-test/a	revision 2	fixable	data 1Gi -> 2Gi
helmfail-test/b	revision 2	not fixable	StatefulSet b refused: spec.serviceName is immutable: the new manifest changes more than the size of a volume; it differs in: spec.serviceName. ...
```

The error text of Helm contains a dump of the whole object and can be several hundred characters;
the plugin shows a short form. `-v` adds the full text of Helm's error under each line.
With several fixable releases a menu appears (fzf if it is on `PATH` and stdin is a terminal, otherwise a
numbered list); not fixable ones are not in the menu.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `[namespace/release]` | menu | repair this release, skip the menu |
| `-n`, `--namespace` | all namespaces | look only in this namespace |
| `--kubeconfig` | `$KUBECONFIG`, then `~/.kube/config` | kubeconfig file |
| `--context` | current context | kubeconfig context |
| `--list` | off | list failed releases, each marked fixable or not fixable |
| `-v`, `--verbose` | off | also show the full error text of Helm |
| `--dry-run` | off | only show the plan |
| `--yes` | off | do not ask for confirmation |
| `--backup-dir` | `$XDG_STATE_HOME/kubectl-helm-failed`, else `~/.local/state/kubectl-helm-failed` | where the backup goes |
| `--timeout` | 10m | longest wait for each waiting step (PVC growth, StatefulSet gone, ready replicas) |
| `--no-wait-ready` | off | do not wait for ready replicas at the end |
| `version` | | print version and commit |

## If something fails

- **Timeout while a PVC grows**: nothing destructive has happened yet. Look at the PVC events
  (`kubectl describe pvc`); some drivers need a Pod restart to finish the file system resize.
- **Create fails after the delete**: the Pods and PVCs are still there. The error prints the backup path and
  the `kubectl create -f` command. The backup holds the old sizes: put the new ones in
  `volumeClaimTemplates` before you create it.

## What was and was not run (2026-12-17)

- Run: unit tests with a fake Kubernetes client (decoding of the release record, choice of the newest
  revision, every refusal, the full repair including backup content and mode, a timeout, a failed create),
  `go vet`, `go build`. Results are written as JUnit XML (`gotestsum --junitfile`).
- Run on a real cluster (a home test cluster, a test namespace, StorageClass with expansion, 2026-12-16): the repair of
  a release (PVC 1Gi to 2Gi online, the Pod was not restarted, the next `helm upgrade` made the release `deployed`),
  `--list` with a fixable and a not fixable release, an explicit not fixable release (refused, exit 1).
- Run on release v0.1.0 (2026-12-17): the release workflow (two builds compared, attestation made and verified);
  SHA-256 of the `linux_amd64` archive against `sha256sums.txt`; `gh attestation verify` on it (exit 0, it prints
  nothing when it is not run in a terminal); `kubectl krew install --manifest-url=...` and `kubectl helm-failed version`
  (printed `v0.1.0` and the commit), then `kubectl krew uninstall`. Only `linux_amd64` was installed.
- Run on release v0.1.2 (2026-12-26): the release workflow (the shared one of `zystem/ci`, all jobs green); the signature of the
  tag (`git tag -v`, good); `gh attestation verify --repo ... --signer-workflow zystem/ci/.github/workflows/release-program.yml`
  on the `linux_amd64` archive (exit 0); its SHA-256 against `SHA256SUMS`. Not run: the other three archives, the SBOM
  files, the cosign check of `SHA256SUMS.sigstore.json`, `kubectl krew install` from the v0.1.2 manifest.
- **Not run**: the fzf menu, a PVC in Pending, a StorageClass without expansion on a real cluster (unit tests
  only), the macOS and arm64 archives, submission to the krew index.
- `govulncheck ./...` with Go 1.26.12 (the version in `go.mod`) and `golang.org/x/net` v0.65.0: no vulnerabilities (2026-12-16).

## More documents

| I want to | Read |
|---|---|
| understand how it is built | [docs/architecture.md](docs/architecture.md) (explanation) |
| know what it does and does not protect | [docs/security.md](docs/security.md) (explanation and reference) |
| report a vulnerability | [SECURITY.md](SECURITY.md) |
| contribute | [CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) |
| see who decides, and what comes next | [GOVERNANCE.md](GOVERNANCE.md), [ROADMAP.md](ROADMAP.md), [CHANGELOG.md](CHANGELOG.md) |

## Fuzzing

The release record (base64, gzip, JSON, read from a Secret) and the manifest in it are untrusted input.
Three Go fuzz targets cover them: `FuzzDecode`, `FuzzShort` (`internal/helmrel`) and `FuzzManifestStatefulSet`
(`internal/fix`). `go test` replays their seeds and saved crashes. One script runs all of them:
`python3 -I tools/fuzz.py --seconds N --corpus DIR --crashes DIR [--cache DIR] --junit FILE` (the corpus and the crashes are kept in the
given folders; `--cache` is where the Go build and module caches go, a folder that may be wiped at any time; the result is JUnit XML, one case per target with the seconds really run). CI runs it for 180 seconds in
all on every change. The long run is on the maintainer's CiNim, every week (5400 seconds, with the corpus kept between runs); its
first run there passed on 2026-12-26 (3 targets, 1801 of 1800 seconds each, no crash; the corpus came over from the earlier runner, the maintainer's Buildbot, whose first run passed on 2026-12-21). The workflow `fuzz-long` stays for a manual run only (it has no schedule). The first run found a real fault: `Short` could cut a character in two.

## Security

See [SECURITY.md](SECURITY.md). The repository has an OpenSSF Scorecard workflow and Dependabot for Actions and Go modules.

## Development

```bash
go vet ./...
J=$(mktemp -d)/junit.xml
go run gotest.tools/gotestsum@v1.13.0 --junitfile "$J" -- ./...
python3 -I tools/check_junit.py "$J"
F=$(mktemp -d)
python3 -I tools/fuzz.py --seconds 90 --corpus "$F/corpus" --crashes "$F/crashes" --junit "$F/fuzz.xml"
```

Release builds use one command line:
`CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$VER -X main.commit=$SHA" ./cmd/kubectl-helm_failed`.
