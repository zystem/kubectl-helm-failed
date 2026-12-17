package fix

import "testing"

// FuzzManifestStatefulSet feeds the manifest of a release revision (untrusted text) to the lookup of
// the StatefulSet. It must not panic or hang.
func FuzzManifestStatefulSet(f *testing.F) {
	f.Add("apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: a\nspec:\n  serviceName: a\n", "a")
	f.Add("---\n---\nkind: ConfigMap\n---\nkind: StatefulSet\nmetadata: {name: a}\n", "a")
	f.Add("", "a")
	f.Add("{", "a")
	f.Add("kind: StatefulSet\nmetadata: {name: a}\nspec: 5\n", "a")
	f.Fuzz(func(t *testing.T, manifest, name string) {
		_, _ = manifestStatefulSet(manifest, name)
	})
}
