# Roadmap

What the project intends to do, and not do, from December 2026 to December 2027. The date is the plan, not a promise.

## Intended

1. **Submit the plugin to the krew index** (`kubectl krew install helm-failed`), and make the later releases reach it
   through the release bot.
2. **Verify the other platforms:** install and run the macOS and arm64 archives and write down the result. Until then
   they are published but not run.
3. **Close the "not run" list in the README** on real clusters: a PVC in `Pending`, a StorageClass without
   expansion, the fzf menu.
4. **Keep the tool true to Kubernetes and Helm:** follow new Kubernetes releases (client-go), fix findings of
   `govulncheck`, CodeQL and the fuzzers within days, release patch versions as needed.
5. **Machine-readable `--list` output** (JSON), if a user asks for it in an issue.

## Not planned

- Making a volume **smaller**: Kubernetes cannot do it.
- Repairing a failure that needs a change of **another immutable field** (`serviceName`, `selector`,
  `podManagementPolicy`, volume template name, access modes, storage class). Such releases stay "not fixable" and
  are only shown: they need a decision of a person.
- Other resource kinds (Deployments, Jobs), Helm 2 release records, or running the deploy itself (the values live in
  the user's deploy tool).
- Telemetry of any kind.
