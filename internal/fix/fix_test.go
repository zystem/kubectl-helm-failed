package fix

import (
	"bytes"
	"context"
	"errors"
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
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/yaml"

	"github.com/zystem/kubectl-helm-failed/internal/helmrel"
)

const (
	ns   = "monitoring"
	name = "logs-server"
)

func q(s string) resource.Quantity { return resource.MustParse(s) }

func liveSTS(size string) *appsv1.StatefulSet {
	sc := "fast"
	one := int32(1)
	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ns, UID: "u-1", ResourceVersion: "42", Generation: 3,
			Annotations:   map[string]string{"meta.helm.sh/release-name": "logs", "meta.helm.sh/release-namespace": ns},
			Labels:        map[string]string{"app.kubernetes.io/managed-by": "Helm", "app": "logs"},
			ManagedFields: []metav1.ManagedFieldsEntry{{Manager: "helm"}},
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas: &one,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "logs"}},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
				ObjectMeta: metav1.ObjectMeta{Name: "data"},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					StorageClassName: &sc,
					Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: q(size)}},
				},
			}},
		},
		Status: appsv1.StatefulSetStatus{ReadyReplicas: 1},
	}
}

func manifest(t *testing.T, s *appsv1.StatefulSet) string {
	t.Helper()
	s = s.DeepCopy()
	s.TypeMeta = metav1.TypeMeta{APIVersion: "apps/v1", Kind: "StatefulSet"}
	b, err := yaml.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	// another object first, to prove the lookup skips it
	return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\n---\n" + string(b)
}

func pvc(size string, phase corev1.PersistentVolumeClaimPhase, class *string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "data-" + name + "-0", Namespace: ns, Labels: map[string]string{"app": "logs"}},
		Spec: corev1.PersistentVolumeClaimSpec{
			StorageClassName: class,
			Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: q(size)}},
		},
		Status: corev1.PersistentVolumeClaimStatus{Phase: phase,
			Capacity: corev1.ResourceList{corev1.ResourceStorage: q(size)}},
	}
}

func storageClass(expand bool) *storagev1.StorageClass {
	return &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "fast"}, AllowVolumeExpansion: &expand}
}

func release(t *testing.T, want *appsv1.StatefulSet) *helmrel.Release {
	return &helmrel.Release{Name: "logs", Namespace: ns, Version: 4, Status: "failed",
		Description: `Upgrade "logs" failed: cannot patch "` + name + `" with kind StatefulSet: Forbidden`,
		Manifest:    manifest(t, want)}
}

func fast() *string { s := "fast"; return &s }

func TestBuildPlan(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(true))
	p, err := Build(context.Background(), cs, release(t, liveSTS("60Gi")))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Resizes) != 1 || p.Resizes[0].PVC != "data-"+name+"-0" || p.Resizes[0].To.Cmp(q("60Gi")) != 0 {
		t.Fatalf("resizes: %+v", p.Resizes)
	}
	var out bytes.Buffer
	p.Describe(&out)
	for _, w := range []string{"40Gi -> 60Gi", "expand PVC", "--cascade=orphan"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("plan lacks %q:\n%s", w, out.String())
		}
	}
}

func TestBuildRefusals(t *testing.T) {
	other := func(mut func(*appsv1.StatefulSet)) *appsv1.StatefulSet {
		s := liveSTS("60Gi")
		mut(s)
		return s
	}
	cases := []struct {
		name    string
		objs    []runtime.Object
		rel     func() *helmrel.Release
		wantErr string
	}{
		{"not a statefulset failure", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				r := release(t, liveSTS("60Gi"))
				r.Description = "timed out waiting for the condition"
				return r
			}, "not a refused patch"},
		{"template count changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) {
					s.Spec.VolumeClaimTemplates = append(s.Spec.VolumeClaimTemplates, *s.Spec.VolumeClaimTemplates[0].DeepCopy())
				}))
			}, "spec.volumeClaimTemplates (number of templates)"},
		{"template renamed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) { s.Spec.VolumeClaimTemplates[0].Name = "other" }))
			}, "spec.volumeClaimTemplates[data] (name)"},
		{"access modes changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) {
					s.Spec.VolumeClaimTemplates[0].Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
				}))
			}, "changes more than the size"},
		{"storage class changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) {
					c := "slow"
					s.Spec.VolumeClaimTemplates[0].Spec.StorageClassName = &c
				}))
			}, "changes more than the size"},
		{"selector changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) { s.Spec.Selector.MatchLabels = map[string]string{"app": "new"} }))
			}, "spec.selector"},
		{"service name changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) { s.Spec.ServiceName = "new" }))
			}, "spec.serviceName"},
		{"pod management policy changed", []runtime.Object{liveSTS("40Gi")},
			func() *helmrel.Release {
				return release(t, other(func(s *appsv1.StatefulSet) { s.Spec.PodManagementPolicy = appsv1.ParallelPodManagement }))
			}, "spec.podManagementPolicy"},
		{"pvc pending", []runtime.Object{liveSTS("40Gi"), pvc("40Gi", corev1.ClaimPending, fast()), storageClass(true)},
			func() *helmrel.Release { return release(t, liveSTS("60Gi")) }, "not Bound"},
		{"expansion off", []runtime.Object{liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(false)},
			func() *helmrel.Release { return release(t, liveSTS("60Gi")) }, "allowVolumeExpansion off"},
		{"pvc without class", []runtime.Object{liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, nil), storageClass(true)},
			func() *helmrel.Release { return release(t, liveSTS("60Gi")) }, "no storage class"},
		{"statefulset missing", nil,
			func() *helmrel.Release { return release(t, liveSTS("60Gi")) }, "get StatefulSet"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cs := fake.NewSimpleClientset(c.objs...)
			_, err := Build(context.Background(), cs, c.rel())
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("want error with %q, got %v", c.wantErr, err)
			}
		})
	}
}

func TestBuildNeverShrinks(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("80Gi", corev1.ClaimBound, fast()), storageClass(true))
	p, err := Build(context.Background(), cs, release(t, liveSTS("60Gi")))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Resizes) != 0 || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "not shrunk") {
		t.Errorf("resizes %+v notes %v", p.Resizes, p.Notes)
	}
}

// addExpandReactor makes a PVC patch set status.capacity as a real provisioner would.
func addExpandReactor(cs *fake.Clientset) {
	cs.PrependReactor("patch", "persistentvolumeclaims", func(a k8stesting.Action) (bool, runtime.Object, error) {
		pa := a.(k8stesting.PatchAction)
		o, err := cs.Tracker().Get(corev1ResourceGVR, pa.GetNamespace(), pa.GetName())
		if err != nil {
			return true, nil, err
		}
		c := o.(*corev1.PersistentVolumeClaim).DeepCopy()
		c.Spec.Resources.Requests[corev1.ResourceStorage] = q("60Gi")
		c.Status.Capacity[corev1.ResourceStorage] = q("60Gi")
		if err := cs.Tracker().Update(corev1ResourceGVR, c, pa.GetNamespace()); err != nil {
			return true, nil, err
		}
		return true, c, nil
	})
}

func TestExecute(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(true))
	addExpandReactor(cs)
	var deleteOpts *metav1.DeleteOptions
	cs.PrependReactor("delete", "statefulsets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		d := a.(k8stesting.DeleteActionImpl).DeleteOptions
		deleteOpts = &d
		return false, nil, nil
	})
	cs.PrependReactor("create", "statefulsets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		s := a.(k8stesting.CreateAction).GetObject().(*appsv1.StatefulSet)
		s.Status.ReadyReplicas = *s.Spec.Replicas
		return false, nil, nil
	})
	p, err := Build(context.Background(), cs, release(t, liveSTS("60Gi")))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "state")
	var out bytes.Buffer
	err = Execute(context.Background(), cs, p, Options{BackupDir: dir, Timeout: 5 * time.Second,
		PollInterval: time.Millisecond, WaitReady: true, Out: &out})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	if deleteOpts == nil || deleteOpts.PropagationPolicy == nil || *deleteOpts.PropagationPolicy != metav1.DeletePropagationOrphan {
		t.Errorf("delete was not --cascade=orphan: %+v", deleteOpts)
	}
	got, err := cs.AppsV1().StatefulSets(ns).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	size := got.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]
	if size.Cmp(q("60Gi")) != 0 {
		t.Errorf("template size %s", size.String())
	}
	if got.Annotations["meta.helm.sh/release-name"] != "logs" || got.Labels["app.kubernetes.io/managed-by"] != "Helm" {
		t.Errorf("Helm ownership metadata lost: %v %v", got.Annotations, got.Labels)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(files) != 1 {
		t.Fatalf("backup files %v %v", files, err)
	}
	st, err := os.Stat(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("backup mode %v", st.Mode().Perm())
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var bk appsv1.StatefulSet
	if err := yaml.Unmarshal(raw, &bk); err != nil {
		t.Fatal(err)
	}
	if bk.Kind != "StatefulSet" || bk.APIVersion != "apps/v1" || bk.UID != "" || bk.ResourceVersion != "" ||
		bk.Generation != 0 || len(bk.ManagedFields) != 0 || bk.Status.ReadyReplicas != 0 {
		t.Errorf("backup not cleaned: %+v", bk.ObjectMeta)
	}
	old := bk.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]
	if old.Cmp(q("40Gi")) != 0 {
		t.Errorf("backup should hold the live (old) size, has %s", old.String())
	}
	if bk.Annotations["meta.helm.sh/release-name"] != "logs" {
		t.Errorf("backup lacks Helm annotations")
	}
}

func TestExecuteTimesOutWhenPVCDoesNotGrow(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(true))
	p, err := Build(context.Background(), cs, release(t, liveSTS("60Gi")))
	if err != nil {
		t.Fatal(err)
	}
	err = Execute(context.Background(), cs, p, Options{BackupDir: t.TempDir(), Timeout: 50 * time.Millisecond,
		PollInterval: 5 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("want timeout, got %v", err)
	}
	// nothing destructive happened
	if _, err := cs.AppsV1().StatefulSets(ns).Get(context.Background(), name, metav1.GetOptions{}); err != nil {
		t.Errorf("StatefulSet must still exist: %v", err)
	}
}

func TestExecuteCreateFailsAfterDelete(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(true))
	addExpandReactor(cs)
	cs.PrependReactor("create", "statefulsets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, os.ErrPermission
	})
	p, err := Build(context.Background(), cs, release(t, liveSTS("60Gi")))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	err = Execute(context.Background(), cs, p, Options{BackupDir: dir, Timeout: time.Second, PollInterval: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "kubectl create -f "+dir) {
		t.Fatalf("error must give the backup path and the create command: %v", err)
	}
}

func TestRefusalIsTyped(t *testing.T) {
	cs := fake.NewSimpleClientset(liveSTS("40Gi"))
	want := liveSTS("60Gi")
	want.Spec.ServiceName = "new"
	want.Spec.Selector.MatchLabels = map[string]string{"app": "new"}
	_, err := Build(context.Background(), cs, release(t, want))
	var r *Refusal
	if !errors.As(err, &r) || len(r.Fields) != 2 || r.Fields[0] != "spec.serviceName" || r.Fields[1] != "spec.selector" {
		t.Fatalf("got %v", err)
	}
}

func TestBuildIgnoresFieldsTheClusterFillsIn(t *testing.T) {
	// the manifest leaves the storage class and the pod management policy out; the live object has them
	w := liveSTS("60Gi")
	w.Spec.VolumeClaimTemplates[0].Spec.StorageClassName = nil
	cs := fake.NewSimpleClientset(liveSTS("40Gi"), pvc("40Gi", corev1.ClaimBound, fast()), storageClass(true))
	live := liveSTS("40Gi")
	live.Spec.PodManagementPolicy = appsv1.OrderedReadyPodManagement
	if err := cs.Tracker().Update(appsGVR, live, ns); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), cs, release(t, w)); err != nil {
		t.Fatal(err)
	}
}
