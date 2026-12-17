package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func relSecret(name, ns string, ver int, status, desc, manifest string) *corev1.Secret {
	b, _ := json.Marshal(map[string]any{"name": name, "namespace": ns, "version": ver, "manifest": manifest,
		"info": map[string]any{"status": status, "description": desc}})
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "sh.helm.release.v1." + name + ".v1", Namespace: ns,
			Labels: map[string]string{"owner": "helm", "name": name, "status": status, "version": "1"}},
		Data: map[string][]byte{"release": []byte(base64.StdEncoding.EncodeToString(b))},
	}
}

func envWith(cs kubernetes.Interface, stdin string) (Env, *bytes.Buffer, *bytes.Buffer) {
	var out, errb bytes.Buffer
	return Env{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb,
		Client: func(string, string) (kubernetes.Interface, error) { return cs, nil },
		Getenv: func(string) string { return "" }}, &out, &errb
}

func TestVersion(t *testing.T) {
	env, out, _ := envWith(nil, "")
	Version, Commit = "1.2.3", "abc"
	defer func() { Version, Commit = "dev", "unknown" }()
	if code := Run([]string{"version"}, env); code != 0 {
		t.Fatal(code)
	}
	if got := out.String(); got != "kubectl-helm_failed version 1.2.3 commit abc\n" {
		t.Errorf("got %q", got)
	}
}

func TestList(t *testing.T) {
	cs := fake.NewSimpleClientset(
		relSecret("logs", "mon", 3, "failed", `cannot patch "x" with kind StatefulSet`, ""),
		relSecret("fine", "mon", 1, "deployed", "ok", ""))
	env, out, _ := envWith(cs, "")
	if code := Run([]string{"--list"}, env); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(out.String(), "mon/logs\trevision 3\t") || strings.Contains(out.String(), "fine") {
		t.Errorf("got %q", out.String())
	}
}

func TestNothingFailed(t *testing.T) {
	env, out, _ := envWith(fake.NewSimpleClientset(), "")
	if code := Run(nil, env); code != 0 || !strings.Contains(out.String(), "no Helm release") {
		t.Errorf("code %d out %q", code, out.String())
	}
}

func TestArgumentErrors(t *testing.T) {
	cs := fake.NewSimpleClientset(relSecret("logs", "mon", 3, "failed", "x", ""))
	for _, args := range [][]string{{"nonsense"}, {"a/b/c", "d"}, {"-n", "other", "mon/logs"}, {"mon/missing"}} {
		env, _, errb := envWith(cs, "")
		if code := Run(args, env); code == 0 || !strings.Contains(errb.String(), "error:") {
			t.Errorf("%v: code %d stderr %q", args, code, errb.String())
		}
	}
}

func TestMenuNumbered(t *testing.T) {
	env, out, _ := envWith(nil, "2\n")
	i, err := menu([]string{"a", "b"}, env)
	if err != nil || i != 1 {
		t.Fatalf("%d %v", i, err)
	}
	if !strings.Contains(out.String(), "1) a") {
		t.Errorf("menu: %q", out.String())
	}
	for _, in := range []string{"0\n", "3\n", "x\n", ""} {
		env, _, _ := envWith(nil, in)
		if _, err := menu([]string{"a", "b"}, env); err == nil {
			t.Errorf("input %q accepted", in)
		}
	}
}

func TestBackupDir(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		flag string
		env  map[string]string
		want string
		err  bool
	}{
		{"/x", nil, "/x", false},
		{"", map[string]string{"XDG_STATE_HOME": "/s"}, "/s/kubectl-helm-failed", false},
		{"", map[string]string{"HOME": "/h"}, "/h/.local/state/kubectl-helm-failed", false},
		{"", nil, "", true},
	}
	for _, c := range cases {
		got, err := backupDir(c.flag, get(c.env))
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%+v: got %q %v", c, got, err)
		}
	}
}

const stsManifest = `apiVersion: apps/v1
kind: StatefulSet
metadata: {name: logs-server}
spec:
  serviceName: %s
  selector: {matchLabels: {app: logs}}
  volumeClaimTemplates:
  - metadata: {name: data}
    spec:
      accessModes: [ReadWriteOnce]
      storageClassName: fast
      resources: {requests: {storage: 60Gi}}
`

func clusterWith(t *testing.T) *fake.Clientset {
	t.Helper()
	sc := "fast"
	yes := true
	live := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "logs-server", Namespace: "mon"},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: "logs",
			Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": "logs"}},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
				ObjectMeta: metav1.ObjectMeta{Name: "data"},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, StorageClassName: &sc,
					Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("40Gi")}}},
			}},
		},
	}
	claim := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "data-logs-server-0", Namespace: "mon", Labels: map[string]string{"app": "logs"}},
		Spec: corev1.PersistentVolumeClaimSpec{StorageClassName: &sc,
			Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("40Gi")}}},
		Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimBound},
	}
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "fast"}, AllowVolumeExpansion: &yes}
	patchMsg := `cannot patch "logs-server" with kind StatefulSet: StatefulSet.apps "logs-server" is invalid: spec.volumeClaimTemplates: Invalid value: [{HUGE}]: field is immutable`
	return fake.NewSimpleClientset(live, claim, class,
		relSecret("good", "mon", 2, "failed", patchMsg, fmt.Sprintf(stsManifest, "logs")),
		relSecret("bad", "mon", 2, "failed", patchMsg, fmt.Sprintf(stsManifest, "other")),
		relSecret("img", "mon", 2, "failed", "timed out waiting for the condition", ""))
}

func TestListMarksFixable(t *testing.T) {
	env, out, _ := envWith(clusterWith(t), "")
	if code := Run([]string{"--list"}, env); code != 0 {
		t.Fatalf("exit %d", code)
	}
	got := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(got) != 3 {
		t.Fatalf("lines: %q", got)
	}
	if got[0] != "mon/bad\trevision 2\tnot fixable\tStatefulSet logs-server refused: spec.volumeClaimTemplates is immutable: "+
		"the new manifest changes more than the size of a volume; it differs in: spec.serviceName. These fields cannot be changed in a live StatefulSet; this tool does not fix that" {
		t.Errorf("bad: %q", got[0])
	}
	if got[1] != "mon/good\trevision 2\tfixable\tdata 40Gi -> 60Gi" {
		t.Errorf("good: %q", got[1])
	}
	if !strings.HasPrefix(got[2], "mon/img\trevision 2\tnot fixable\ttimed out") {
		t.Errorf("img: %q", got[2])
	}
	if strings.Contains(out.String(), "HUGE") {
		t.Error("the dump of the object is shown without -v")
	}
}

func TestListVerboseShowsFullError(t *testing.T) {
	env, out, _ := envWith(clusterWith(t), "")
	if code := Run([]string{"--list", "-v"}, env); code != 0 {
		t.Fatal(code)
	}
	if strings.Count(out.String(), "full error of Helm:") != 3 || !strings.Contains(out.String(), "{HUGE}") {
		t.Errorf("got %q", out.String())
	}
}

func TestExplicitNotFixableIsAnError(t *testing.T) {
	env, _, errb := envWith(clusterWith(t), "")
	if code := Run([]string{"mon/bad"}, env); code == 0 || !strings.Contains(errb.String(), "spec.serviceName") {
		t.Errorf("code %d stderr %q", code, errb.String())
	}
}

func TestMenuOffersOnlyFixable(t *testing.T) {
	// good is the only fixable one, so there is no menu: --dry-run goes straight to its plan
	env, out, _ := envWith(clusterWith(t), "")
	env.Pick = func([]string) (int, error) { t.Error("menu shown for one fixable release"); return 0, nil }
	if code := Run([]string{"--dry-run"}, env); code != 0 {
		t.Fatal(code)
	}
	for _, w := range []string{"2 more failed release(s)", "Release mon/good", "data                 40Gi -> 60Gi"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("lacks %q in %q", w, out.String())
		}
	}
}

func TestNothingFixable(t *testing.T) {
	cs := fake.NewSimpleClientset(relSecret("img", "mon", 2, "failed", "timed out waiting for the condition", ""))
	env, _, errb := envWith(cs, "")
	if code := Run(nil, env); code == 0 || !strings.Contains(errb.String(), "no failed release can be repaired") {
		t.Errorf("code %d stderr %q", code, errb.String())
	}
}

// growOnPatch makes a PVC patch set status.capacity, as a storage driver does.
func growOnPatch(cs *fake.Clientset) {
	gvr := schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}
	cs.PrependReactor("patch", "persistentvolumeclaims", func(a k8stesting.Action) (bool, runtime.Object, error) {
		pa := a.(k8stesting.PatchAction)
		o, err := cs.Tracker().Get(gvr, pa.GetNamespace(), pa.GetName())
		if err != nil {
			return true, nil, err
		}
		c := o.(*corev1.PersistentVolumeClaim).DeepCopy()
		c.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("60Gi")
		c.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("60Gi")}
		return true, c, cs.Tracker().Update(gvr, c, pa.GetNamespace())
	})
}

func TestRepairAsksAndDoes(t *testing.T) {
	cs := clusterWith(t)
	growOnPatch(cs)
	env, out, _ := envWith(cs, "y\n")
	env.PollInterval = time.Millisecond
	dir := t.TempDir()
	if code := Run([]string{"--no-wait-ready", "--backup-dir", dir, "mon/good"}, env); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	for _, w := range []string{"Do it? [y/N]", "backup of the StatefulSet", "Done. Run your deploy"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output lacks %q:\n%s", w, out.String())
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if len(files) != 1 {
		t.Errorf("backup files: %v", files)
	}
	s, err := cs.AppsV1().StatefulSets("mon").Get(context.Background(), "logs-server", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if q := s.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]; q.Cmp(resource.MustParse("60Gi")) != 0 {
		t.Errorf("template size %s", q.String())
	}
}

func TestRepairDeclined(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "no\n", ""} {
		cs := clusterWith(t)
		env, out, _ := envWith(cs, answer)
		if code := Run([]string{"--backup-dir", t.TempDir(), "mon/good"}, env); code != 0 {
			t.Fatalf("exit %d", code)
		}
		if !strings.Contains(out.String(), "nothing was changed") {
			t.Errorf("answer %q: %s", answer, out.String())
		}
		s, _ := cs.AppsV1().StatefulSets("mon").Get(context.Background(), "logs-server", metav1.GetOptions{})
		if q := s.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]; q.Cmp(resource.MustParse("40Gi")) != 0 {
			t.Errorf("answer %q changed the StatefulSet: %s", answer, q.String())
		}
	}
}

func TestMenuChoiceAmongSeveral(t *testing.T) {
	cs := clusterWith(t)
	// a second fixable release, for the same StatefulSet
	extra := relSecret("good2", "mon", 2, "failed",
		`cannot patch "logs-server" with kind StatefulSet: StatefulSet.apps "logs-server" is invalid: spec.volumeClaimTemplates: Invalid value: []: field is immutable`,
		fmt.Sprintf(stsManifest, "logs"))
	if _, err := cs.CoreV1().Secrets("mon").Create(context.Background(), extra, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	env, out, _ := envWith(cs, "")
	var offered []string
	env.Pick = func(items []string) (int, error) { offered = items; return 1, nil }
	if code := Run([]string{"--dry-run"}, env); code != 0 {
		t.Fatal(code)
	}
	if len(offered) != 2 || !strings.HasPrefix(offered[0], "mon/good ") || !strings.HasPrefix(offered[1], "mon/good2 ") {
		t.Errorf("offered %q", offered)
	}
	if !strings.Contains(out.String(), "Release mon/good2") {
		t.Errorf("plan is not of the chosen release: %s", out.String())
	}
	env.Pick = func([]string) (int, error) { return 0, errors.New("no release chosen") }
	if code := Run([]string{"--dry-run"}, env); code == 0 {
		t.Error("a refused menu must fail")
	}
}

func TestNamespaceFlagAndHelp(t *testing.T) {
	cs := clusterWith(t)
	env, out, _ := envWith(cs, "")
	if code := Run([]string{"--list", "-n", "other"}, env); code != 0 || !strings.Contains(out.String(), "no Helm release") {
		t.Errorf("code %d out %q", code, out.String())
	}
	env, _, errb := envWith(cs, "")
	if code := Run([]string{"-h"}, env); code != 0 || !strings.Contains(errb.String(), "Usage:") {
		t.Errorf("help: code %d err %q", code, errb.String())
	}
}

func TestClientErrors(t *testing.T) {
	env, _, errb := envWith(nil, "")
	env.Client = func(string, string) (kubernetes.Interface, error) { return nil, errors.New("no cluster") }
	if code := Run([]string{"--list"}, env); code == 0 || !strings.Contains(errb.String(), "no cluster") {
		t.Errorf("code %d err %q", code, errb.String())
	}
	if _, err := newClient(filepath.Join(t.TempDir(), "missing"), ""); err == nil {
		t.Error("missing kubeconfig accepted")
	}
	kc := filepath.Join(t.TempDir(), "kubeconfig")
	cfg := "apiVersion: v1\nkind: Config\nclusters: [{name: c, cluster: {server: 'https://127.0.0.1:1'}}]\n" +
		"users: [{name: u, user: {token: x}}]\ncontexts: [{name: ctx, context: {cluster: c, user: u}}]\ncurrent-context: ctx\n"
	if err := os.WriteFile(kc, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if cs, err := newClient(kc, ""); err != nil || cs == nil {
		t.Errorf("valid kubeconfig: %v", err)
	}
	if e := DefaultEnv(); e.Client == nil || e.Getenv == nil {
		t.Error("DefaultEnv is incomplete")
	}
}
