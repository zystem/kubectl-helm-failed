# Governance

## Model

A single-maintainer project. The maintainer decides what is merged, released and supported.

## Roles and responsibilities

| Role | Who | What they do |
|---|---|---|
| Maintainer | [@zystem](https://github.com/zystem) | decides scope; reviews and merges pull requests; makes releases; answers vulnerability reports ([SECURITY.md](SECURITY.md)); enforces the [Code of Conduct](CODE_OF_CONDUCT.md); keeps the repository settings, the signing and release workflows and the CI checks working |
| Contributor | anyone | opens issues and pull requests under [CONTRIBUTING.md](CONTRIBUTING.md) |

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
