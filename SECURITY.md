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

## Verifying a release tag

From the release after v0.1.1 the release tag is signed with the maintainer's SSH key. The tags v0.1.0 and v0.1.1 are
annotated but **not** signed. The public key (ED25519, fingerprint `SHA256:lW4afK66UsIcTD4xXiwz2vutEsLvEYqYk+pTx+MuPHo`):

```
zystem@users.noreply.github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHPp5WWSw0xFjlzPEtln90NY8dc7MUvkun/14yTINPM/
```

Save that line as `allowed_signers`, fetch the tags, and check one:

```bash
git -c gpg.ssh.allowedSignersFile=allowed_signers tag -v vX.Y.Z
```

A good tag prints a line like this (taken from a throwaway test tag on 2026-12-20, not from a release; the part
after it is the tag's own text):

```
Good "git" signature for zystem@users.noreply.github.com with ED25519 key SHA256:lW4afK66UsIcTD4xXiwz2vutEsLvEYqYk+pTx+MuPHo
```

Not run: the check on a real release tag, because no signed release exists yet. The release files have their own
signed provenance (see the README).

## What the tool touches

`kubectl helm-failed` reads Helm release Secrets and, for a release you pick, patches PVCs, deletes a
StatefulSet with `--cascade=orphan` and creates it again. It writes a backup of the live StatefulSet
(mode 0600) to `$XDG_STATE_HOME/kubectl-helm-failed`. The release record (base64, gzip, JSON) and the manifest
in it are untrusted input and are fuzzed (`internal/helmrel`, `internal/fix`).
