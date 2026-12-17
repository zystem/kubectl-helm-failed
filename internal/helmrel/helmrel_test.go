package helmrel

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// Encode builds the value Helm stores under the "release" key of a release Secret.
func encode(t *testing.T, name, ns string, ver int, status, desc, manifest string, gz bool) []byte {
	t.Helper()
	rec := map[string]any{"name": name, "namespace": ns, "version": ver, "manifest": manifest,
		"info": map[string]any{"status": status, "description": desc}}
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if gz {
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		b = buf.Bytes()
	}
	return []byte(base64.StdEncoding.EncodeToString(b))
}

func secret(t *testing.T, name, ns string, ver int, status, desc string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "sh.helm.release.v1." + name + ".v" + strconv.Itoa(ver), Namespace: ns,
			Labels: map[string]string{"owner": "helm", "name": name, "status": status, "version": strconv.Itoa(ver)},
		},
		Data: map[string][]byte{"release": encode(t, name, ns, ver, status, desc, "m", true)},
	}
}

func TestDecodeRoundTrip(t *testing.T) {
	for _, gz := range []bool{true, false} {
		raw := encode(t, "logs", "mon", 7, "failed", "boom", "kind: X", gz)
		r, err := Decode(raw)
		if err != nil {
			t.Fatalf("gzip=%v: %v", gz, err)
		}
		if r.Name != "logs" || r.Namespace != "mon" || r.Version != 7 || r.Status != "failed" ||
			r.Description != "boom" || r.Manifest != "kind: X" {
			t.Errorf("gzip=%v: got %+v", gz, r)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	if _, err := Decode([]byte("!!!not base64")); err == nil {
		t.Error("bad base64 accepted")
	}
	if _, err := Decode([]byte(base64.StdEncoding.EncodeToString([]byte("not json")))); err == nil {
		t.Error("bad JSON accepted")
	}
	bad := append([]byte{0x1f, 0x8b, 0x08, 0x00}, []byte("garbage")...)
	if _, err := Decode([]byte(base64.StdEncoding.EncodeToString(bad))); err == nil {
		t.Error("bad gzip accepted")
	}
}

func TestStatefulSetFromDescription(t *testing.T) {
	desc := `Upgrade "logs" failed: cannot patch "logs-victoria-logs-single-server" with kind StatefulSet: StatefulSet.apps "logs-victoria-logs-single-server" is invalid: spec: Forbidden: updates to statefulset spec for fields other than 'replicas' are forbidden`
	got := (&Release{Description: desc}).StatefulSet()
	if got != "logs-victoria-logs-single-server" {
		t.Errorf("got %q", got)
	}
	if got := (&Release{Description: "timed out waiting for the condition"}).StatefulSet(); got != "" {
		t.Errorf("other failure gave %q", got)
	}
}

func TestListFailedNewestRevision(t *testing.T) {
	cs := fake.NewSimpleClientset(
		// a: v1 deployed, v2 failed -> listed
		secret(t, "a", "ns1", 1, "superseded", "ok"),
		secret(t, "a", "ns1", 2, "failed", "bad"),
		// b: v1 failed, v2 deployed -> repaired by a later revision, not listed
		secret(t, "b", "ns1", 1, "failed", "bad"),
		secret(t, "b", "ns1", 2, "deployed", "ok"),
		// c: v9 failed, v10 failed (string order would pick v9) -> v10
		secret(t, "c", "ns2", 9, "failed", "nine"),
		secret(t, "c", "ns2", 10, "failed", "ten"),
	)
	got, err := ListFailed(context.Background(), cs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d releases: %+v", len(got), got)
	}
	if got[0].Name != "a" || got[0].Version != 2 {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].Name != "c" || got[1].Version != 10 || got[1].Description != "ten" {
		t.Errorf("second: %+v", got[1])
	}
	one, err := ListFailed(context.Background(), cs, "ns2")
	if err != nil || len(one) != 1 || one[0].Name != "c" {
		t.Errorf("namespace filter: %v %+v", err, one)
	}
}

func TestFieldAndShort(t *testing.T) {
	long := `Upgrade "demo" failed: cannot patch "demo" with kind StatefulSet: StatefulSet.apps "demo" is invalid: spec.volumeClaimTemplates: Invalid value: [{"name":"data","Spec":{"AccessModes":["ReadWriteOnce"]}}]: field is immutable`
	r := &Release{Description: long}
	if r.Field() != "spec.volumeClaimTemplates" {
		t.Errorf("field %q", r.Field())
	}
	if got := r.Short(); got != "StatefulSet demo refused: spec.volumeClaimTemplates is immutable" {
		t.Errorf("short %q", got)
	}
	old := &Release{Description: `cannot patch "x" with kind StatefulSet: StatefulSet.apps "x" is invalid: spec: Forbidden: updates to statefulset spec for fields other than 'replicas' are forbidden`}
	if old.Field() != "spec" {
		t.Errorf("old format: %q", old.Field())
	}
	other := &Release{Description: strings.Repeat("timed out ", 40)}
	if s := other.Short(); len(s) > 125 || !strings.HasSuffix(s, "...") {
		t.Errorf("other: %q", s)
	}
}

// Found by fuzzing: Short cut the text by bytes and could end in the middle of a character.
func TestShortDoesNotCutACharacter(t *testing.T) {
	r := &Release{Description: "a" + strings.Repeat("ж", 200)}
	got := r.Short()
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "...") {
		t.Errorf("got %q", got)
	}
}
