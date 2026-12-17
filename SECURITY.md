# Security policy

## Reporting a vulnerability

Please report a vulnerability privately with GitHub's
[private vulnerability reporting](https://github.com/zystem/kubectl-helm-failed/security/advisories/new)
(Security tab, "Report a vulnerability"). Do not open a public issue for it.

Say which version (`kubectl helm-failed version`), what you did, and what you saw.

## What to expect (coordinated disclosure)

This is a one-person project. The timeframes are targets:

| Step | Target |
|---|---|
| Acknowledge the report | within 7 days |
| First assessment (accepted, not a vulnerability, needs more information) | within 14 days |
| Fix released, or a decision and its reasons written to the reporter | within 90 days |
| Public disclosure | after the fix is released, or at 90 days, whichever is first; earlier by agreement with the reporter |

The reporter is credited in the advisory and the release notes, unless they ask not to be.

## Published vulnerability data

Every vulnerability that is fixed is published as a GitHub Security Advisory
(<https://github.com/zystem/kubectl-helm-failed/security/advisories>) with the affected and fixed versions, a CVE
requested through GitHub, and a line in the [CHANGELOG](CHANGELOG.md). If a vulnerability in a dependency does not affect
this tool, a VEX statement ("not affected", with the reason) is published with the advisory or the release notes.

## Supported versions and duration of support

| Release | Support |
|---|---|
| The newest release | gets bug fixes and security fixes |
| Any older release | gets no fixes from the day a newer release is published; upgrade to the newest |

Security updates for a release stop when the next release is published. The command-line interface is kept
compatible inside one minor version, so an upgrade is replacing the binary (or `kubectl krew upgrade`).

## What the tool touches

`kubectl helm-failed` reads Helm release Secrets and, for a release you pick, patches PVCs, deletes a
StatefulSet with `--cascade=orphan` and creates it again. It writes a backup of the live StatefulSet
(mode 0600) to `$XDG_STATE_HOME/kubectl-helm-failed`. The release record (base64, gzip, JSON) and the manifest
in it are untrusted input and are fuzzed (`internal/helmrel`, `internal/fix`).
