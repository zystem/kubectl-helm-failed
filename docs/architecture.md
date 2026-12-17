# Architecture

How the program is built. (Explanation page; for use see the [README](../README.md).)

## Parts

```
cmd/kubectl-helm_failed   main: sets version and commit, calls cli.Run
internal/cli              flags, kubeconfig, list, menu (fzf or numbered), y/N question, output
internal/helmrel          reads Helm release records from Secrets (decode, newest revision, short error text)
internal/fix              Build: the plan and the refusals;  Execute: the four changes in the cluster
tools/                    release build, JUnit/coverage/gofmt checks, fuzz runner (Python, standard library)
```

The only outside system is the Kubernetes API server, reached with `client-go` and the user's kubeconfig. There is no
other network access, no state outside the backup file, no telemetry.

## Flow

```
kubeconfig ──> clientset
helmrel.ListFailed  : Secrets owner=helm,status=failed ─> newest revision of each release ─> Decode
fix.Build (no change in the cluster), per release:
    manifest of the failed revision ─> the StatefulSet named in Helm's error
    live StatefulSet vs manifest    ─> refuse if any immutable field differs (other than a template size)
    PVCs of the StatefulSet         ─> refuse if not Bound, no class, class without expansion; never shrink
cli: list (fixable / not fixable), menu among fixable, plan, y/N
fix.Execute:
    1. patch each PVC, wait until status.capacity reaches the size
    2. read the LIVE StatefulSet, drop server-set fields, write the backup (0600)
    3. delete it with propagationPolicy=Orphan, wait until it is gone
    4. create it again with the new sizes, wait for ready replicas
```

## Why it is built this way

- **The API rejects the whole patch**, so the live StatefulSet is unchanged and only the Helm revision is
  `failed`. Recreating the StatefulSet with the new sizes makes the next deploy a no-op.
- **The copy comes from the live object, not from the manifest**: only the live one carries the
  `meta.helm.sh/*` annotations and the `managed-by` label that Helm needs.
- **Decide by comparing objects, not by reading the error text.** The text is a hint for people; `Build` compares the
  live StatefulSet with the manifest field by field and refuses on any other difference.
- **Nothing destructive before the checks.** `Build` changes nothing. In `Execute` the PVC expansion (harmless, one
  way) comes first; the delete comes after the backup is on disk. If the create fails, the error prints the backup
  path and the command to run.

## Quality gates

Unit tests with a fake client (coverage at least 80 percent, checked in CI), fuzz targets for the release record and
the manifest, `gofmt`, `go vet`, `govulncheck`, CodeQL, a reproducible release build checked on every change.
