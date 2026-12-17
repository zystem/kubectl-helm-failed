# Security policy

## Reporting a vulnerability

Please report a vulnerability privately with GitHub's
[private vulnerability reporting](https://github.com/zystem/kubectl-helm-failed/security/advisories/new)
(Security tab, "Report a vulnerability"). Do not open a public issue for it.

Say which version (`kubectl helm-failed version`), what you did, and what you saw. This is a one-person
project: expect an answer in a few days, and a fix or a decision before any public disclosure.

## Supported versions

Only the newest release gets fixes.

## What the tool touches

`kubectl helm-failed` reads Helm release Secrets and, for a release you pick, patches PVCs, deletes a
StatefulSet with `--cascade=orphan` and creates it again. It writes a backup of the live StatefulSet
(mode 0600) to `$XDG_STATE_HOME/kubectl-helm-failed`. The release record (base64, gzip, JSON) and the manifest
in it are untrusted input and are fuzzed (`internal/helmrel`, `internal/fix`).
