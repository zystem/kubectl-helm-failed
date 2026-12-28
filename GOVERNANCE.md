# Governance

## Model

A project with one owner and one second maintainer (write access). The owner decides what is merged, released and supported.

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
| [@Juliesergienko](https://github.com/Juliesergienko) (second maintainer) | write access to the repository: issues, pull requests, merges, tags and releases. Not the settings, the rulesets, the security advisories or the Secrets. |

Checked with `gh api repos/zystem/kubectl-helm-failed/collaborators` on 2026-12-20: `zystem` has admin, `Juliesergienko` has write.
This list is updated in the same change that gives anyone access.

## If one maintainer cannot go on

The project must be able to create and close issues, accept changes and release a version within a week of the loss of
either maintainer. What each one needs, and where it is:

| Task | What it needs | Who can do it |
|---|---|---|
| create and close issues, label and answer | write access | either |
| review and merge a pull request | write access; the required checks pass (the ruleset on `main`: `test`, `govulncheck`, `analyze`, `dco`) | either |
| make a release | write access to push a tag `vX.Y.Z`, signed with the maintainer's own SSH key (both public keys are in [docs/allowed_signers](docs/allowed_signers)); the workflow `release.yml` builds from a clean tree and calls the shared `release-program.yml` of `zystem/ci`, which attests every file with its own identity (the run's OIDC token) and creates the release; the steps are in the section "Releasing" of [CONTRIBUTING.md](CONTRIBUTING.md) | either |
| update the dependencies | Dependabot opens the pull requests; merge them | either |
| change the settings of the repository, the rulesets, the security settings, give or take access | admin | the owner only (a personal repository has no role between write and owner) |
| read private vulnerability reports | admin or security manager | the owner only; see [SECURITY.md](SECURITY.md) |

Nothing else is needed: the CI keeps no secret that a person could lose (releases use the run's own token, there is no
signing key to hand over), the project has no domain name, and the licence (MIT) lets anyone who has the repository
carry on. If the **owner** cannot go on, the second maintainer carries on with write access as above; taking over the
settings needs the owner's account to be handed over or the repository to be transferred.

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

## Continuity: what is still weak

Stated plainly:

- The bus factor is **1** in the sense of who writes the code: nearly all of it is written by the maintainer. The second
  maintainer has write access and can merge, tag and release, but has not yet written a share of the code.
- Only the owner has admin: settings, rulesets and private vulnerability reports stay with one person (table above).
- What protects users meanwhile: the licence is MIT, the source, the tags and the releases are public, the builds are
  reproducible (`tools/release.py --check-reproducible`), and anyone can fork and release their own build.
