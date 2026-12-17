# Governance

## Model

A single-maintainer project. The maintainer decides what is merged, released and supported.

## Roles and responsibilities

| Role | Who | What they do |
|---|---|---|
| Maintainer | [@zystem](https://github.com/zystem) | decides scope; reviews and merges pull requests; makes releases; answers vulnerability reports ([SECURITY.md](SECURITY.md)); enforces the [Code of Conduct](CODE_OF_CONDUCT.md); keeps the repository settings, the signing and release workflows and the CI checks working |
| Contributor | anyone | opens issues and pull requests under [CONTRIBUTING.md](CONTRIBUTING.md) |

## Members with access to sensitive resources

Sensitive resources: the repository settings and rulesets, the release workflow and its signing identity, the GitHub
Security Advisories (private reports), Actions settings, and the repository's Secrets.

| Member | Access |
|---|---|
| [@zystem](https://github.com/zystem) (maintainer, repository owner) | all of the above |

Nobody else has access. This list is updated in the same change that gives anyone access.

## Reviewing collaborators before they get access

Policy for granting escalated permissions (write, maintain, admin, or access to security advisories and Actions
settings):

1. A person is considered only after several accepted contributions, so that their work and conduct are known.
2. The maintainer reviews those contributions and the person's public history, and writes the decision and reason in an
   issue.
3. Access starts at the lowest level that does the job (triage before write); admin is not given.
4. The account must have two-factor authentication on (GitHub requires it for contributors).
5. Access is removed when it is no longer needed, or on a breach of the Code of Conduct.

## How decisions are made

- Changes go through pull requests; the required checks (`test`, `govulncheck`) must pass.
- There is no required second reviewer: with one maintainer it would block every merge. Quality comes from the
  checks, the test and coverage policy, and fuzzing.
- Disagreements about scope are decided by the maintainer, with the reasons written in the issue.

## Continuity: what is not in place

Stated plainly, because it is a weakness:

- The bus factor is **1**. Only the maintainer has write access to the repository, the release workflow and the
  signing identity (the GitHub Actions workflow in this repository).
- No second person is named who could continue the project. If the maintainer is unable to continue, the
  project stops receiving fixes.
- What protects users meanwhile: the license is MIT, the source, the tags and the releases are public, the builds are
  reproducible (`tools/release.py --check-reproducible`), and anyone can fork and release their own build.

This section is changed when a second maintainer is added.
