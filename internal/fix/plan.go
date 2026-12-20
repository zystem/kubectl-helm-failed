// Package fix repairs a Helm release that failed because the size in the volumeClaimTemplates
// of a StatefulSet was changed (Kubernetes forbids changing that field of a live StatefulSet).
package fix

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes"

	"github.com/zystem/kubectl-helm-failed/internal/helmrel"
)

// Resize is one PersistentVolumeClaim that has to grow.
type Resize struct {
	PVC      string
	From, To resource.Quantity
}

// Plan is what Execute will do. Build changes nothing in the cluster.
type Plan struct {
	Release     *helmrel.Release
	Namespace   string
	StatefulSet string
	Live        *appsv1.StatefulSet
	// Desired is the size per volumeClaimTemplate name, taken from the manifest of the failed revision.
	Desired map[string]resource.Quantity
	Resizes []Resize
	Notes   []string
}

// Build reads the failed release and the cluster and returns the plan, or an error that says
// why this release cannot be repaired by this tool.
func Build(ctx context.Context, cs kubernetes.Interface, rel *helmrel.Release) (*Plan, error) {
	name := rel.StatefulSet()
	if name == "" {
		return nil, refuse("the failure is not a refused patch of a StatefulSet; this tool does not fix it")
	}
	want, err := manifestStatefulSet(rel.Manifest, name)
	if err != nil {
		return nil, err
	}
	live, err := cs.AppsV1().StatefulSets(rel.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("get StatefulSet %s/%s: %w", rel.Namespace, name, err)
	}
	p := &Plan{Release: rel, Namespace: rel.Namespace, StatefulSet: name, Live: live,
		Desired: map[string]resource.Quantity{}}
	if err := p.compareSpec(want); err != nil {
		return nil, err
	}
	if err := p.findResizes(ctx, cs); err != nil {
		return nil, err
	}
	return p, nil
}

func manifestStatefulSet(manifest, name string) (*appsv1.StatefulSet, error) {
	dec := k8syaml.NewYAMLOrJSONDecoder(strings.NewReader(manifest), 4096)
	for {
		var obj map[string]interface{}
		if err := dec.Decode(&obj); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("StatefulSet %q is not in the manifest of the failed revision", name)
			}
			return nil, fmt.Errorf("manifest of the failed revision: %w", err)
		}
		u := unstructured.Unstructured{Object: obj}
		if u.GetKind() != "StatefulSet" || u.GetName() != name {
			continue
		}
		var s appsv1.StatefulSet
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj, &s); err != nil {
			return nil, fmt.Errorf("StatefulSet %q in the manifest: %w", name, err)
		}
		return &s, nil
	}
}

// Refusal is the reason this tool does not repair a release. It is not a fault of the tool or of
// the cluster: the release needs a change that only a person can judge.
type Refusal struct {
	Msg string
	// Fields are the immutable StatefulSet fields that differ, when that is the reason.
	Fields []string
}

func (r *Refusal) Error() string { return r.Msg }

func refuse(format string, a ...any) error { return &Refusal{Msg: fmt.Sprintf(format, a...)} }

// compareSpec fills Desired, and refuses when the new manifest differs from the live StatefulSet in
// any immutable field other than the size of a volumeClaimTemplate: recreating the StatefulSet
// would then hide a change nobody looked at. Mutable fields (template, replicas, updateStrategy,
// minReadySeconds, ordinals, persistentVolumeClaimRetentionPolicy) are not compared: the next
// deploy applies them.
func (p *Plan) compareSpec(want *appsv1.StatefulSet) error {
	l, w := p.Live.Spec, want.Spec
	var diffs []string
	if l.ServiceName != w.ServiceName {
		diffs = append(diffs, "spec.serviceName")
	}
	if !equality.Semantic.DeepEqual(l.Selector, w.Selector) {
		diffs = append(diffs, "spec.selector")
	}
	wantPMP := w.PodManagementPolicy
	if wantPMP == "" {
		wantPMP = appsv1.OrderedReadyPodManagement
	}
	livePMP := l.PodManagementPolicy
	if livePMP == "" {
		livePMP = appsv1.OrderedReadyPodManagement
	}
	if livePMP != wantPMP {
		diffs = append(diffs, "spec.podManagementPolicy")
	}
	if len(l.VolumeClaimTemplates) != len(w.VolumeClaimTemplates) {
		diffs = append(diffs, "spec.volumeClaimTemplates (number of templates)")
	} else {
		byName := map[string]corev1.PersistentVolumeClaim{}
		for _, t := range w.VolumeClaimTemplates {
			byName[t.Name] = t
		}
		for _, lt := range l.VolumeClaimTemplates {
			wt, ok := byName[lt.Name]
			path := "spec.volumeClaimTemplates[" + lt.Name + "]"
			if !ok {
				diffs = append(diffs, path+" (name)")
				continue
			}
			if !reflect.DeepEqual(lt.Spec.AccessModes, wt.Spec.AccessModes) {
				diffs = append(diffs, path+".spec.accessModes")
			}
			// A value left out of the manifest is filled in by the cluster (the default class).
			if wt.Spec.StorageClassName != nil && !reflect.DeepEqual(lt.Spec.StorageClassName, wt.Spec.StorageClassName) {
				diffs = append(diffs, path+".spec.storageClassName")
			}
			if wt.Spec.VolumeMode != nil && !reflect.DeepEqual(lt.Spec.VolumeMode, wt.Spec.VolumeMode) {
				diffs = append(diffs, path+".spec.volumeMode")
			}
			size, ok := wt.Spec.Resources.Requests[corev1.ResourceStorage]
			if !ok {
				diffs = append(diffs, path+".spec.resources.requests.storage (missing)")
				continue
			}
			p.Desired[lt.Name] = size
		}
	}
	if len(diffs) > 0 {
		return &Refusal{Fields: diffs, Msg: "the new manifest changes more than the size of a volume; it differs in: " +
			strings.Join(diffs, ", ") + ". These fields cannot be changed in a live StatefulSet; this tool does not fix that"}
	}
	return nil
}

func (p *Plan) findResizes(ctx context.Context, cs kubernetes.Interface) error {
	sel, err := metav1.LabelSelectorAsSelector(p.Live.Spec.Selector)
	if err != nil {
		return fmt.Errorf("selector of the StatefulSet: %w", err)
	}
	pvcs, err := cs.CoreV1().PersistentVolumeClaims(p.Namespace).List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
	if err != nil {
		return fmt.Errorf("list PVCs: %w", err)
	}
	for tmpl, size := range p.Desired {
		prefix := tmpl + "-" + p.StatefulSet + "-"
		for i := range pvcs.Items {
			c := &pvcs.Items[i]
			if !isOrdinal(strings.TrimPrefix(c.Name, prefix)) || !strings.HasPrefix(c.Name, prefix) {
				continue
			}
			cur := c.Spec.Resources.Requests[corev1.ResourceStorage]
			switch cmp := cur.Cmp(size); {
			case cmp < 0:
				if c.Status.Phase != corev1.ClaimBound {
					return refuse("PVC %s is %s, not Bound: it cannot be expanded; delete its Pod and the PVC and let the StatefulSet make it again", c.Name, c.Status.Phase)
				}
				if err := p.checkExpandable(ctx, cs, c); err != nil {
					return err
				}
				p.Resizes = append(p.Resizes, Resize{PVC: c.Name, From: cur, To: size})
			case cmp > 0:
				p.Notes = append(p.Notes, fmt.Sprintf("PVC %s is %s, larger than the new %s: it is not shrunk (Kubernetes cannot)", c.Name, cur.String(), size.String()))
			}
		}
	}
	return nil
}

func isOrdinal(s string) bool {
	_, err := strconv.ParseUint(s, 10, 32)
	return err == nil
}

func (p *Plan) checkExpandable(ctx context.Context, cs kubernetes.Interface, c *corev1.PersistentVolumeClaim) error {
	if c.Spec.StorageClassName == nil || *c.Spec.StorageClassName == "" {
		return refuse("PVC %s has no storage class: it cannot be expanded", c.Name)
	}
	sc, err := cs.StorageV1().StorageClasses().Get(ctx, *c.Spec.StorageClassName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get StorageClass %s: %w", *c.Spec.StorageClassName, err)
	}
	if sc.AllowVolumeExpansion == nil || !*sc.AllowVolumeExpansion {
		return refuse("StorageClass %s of PVC %s has allowVolumeExpansion off", sc.Name, c.Name)
	}
	return nil
}

// TemplatesDiffer reports whether the live StatefulSet still has an old size in a template.
func (p *Plan) TemplatesDiffer() bool {
	for _, t := range p.Live.Spec.VolumeClaimTemplates {
		cur := t.Spec.Resources.Requests[corev1.ResourceStorage]
		if cur.Cmp(p.Desired[t.Name]) != 0 {
			return true
		}
	}
	return false
}

// NothingToDo is true when sizes already match everywhere.
func (p *Plan) NothingToDo() bool { return len(p.Resizes) == 0 && !p.TemplatesDiffer() }

// Sizes is a one-line summary of the size changes, for lists.
func (p *Plan) Sizes() string {
	var parts []string
	for _, t := range p.Live.Spec.VolumeClaimTemplates {
		cur := t.Spec.Resources.Requests[corev1.ResourceStorage]
		d := p.Desired[t.Name]
		if cur.Cmp(d) != 0 {
			parts = append(parts, fmt.Sprintf("%s %s -> %s", t.Name, cur.String(), d.String()))
		}
	}
	if len(parts) == 0 {
		return "sizes already match"
	}
	return strings.Join(parts, ", ")
}

// Describe prints the plan for a person.
func (p *Plan) Describe(w io.Writer) {
	_, _ = fmt.Fprintf(w, "Release %s/%s, revision %d is failed:\n  %s\n\n", p.Namespace, p.Release.Name, p.Release.Version, p.Release.Short())
	_, _ = fmt.Fprintf(w, "StatefulSet %s/%s\n", p.Namespace, p.StatefulSet)
	for _, t := range p.Live.Spec.VolumeClaimTemplates {
		cur := t.Spec.Resources.Requests[corev1.ResourceStorage]
		d := p.Desired[t.Name]
		_, _ = fmt.Fprintf(w, "  template %-20s %s -> %s\n", t.Name, cur.String(), d.String())
	}
	if p.NothingToDo() {
		_, _ = fmt.Fprintln(w, "\nSizes already match: nothing to do. Run the deploy (helmfile apply) again.")
	} else {
		_, _ = fmt.Fprintln(w, "\nSteps:")
		n := 1
		for _, r := range p.Resizes {
			_, _ = fmt.Fprintf(w, "  %d. expand PVC %s: %s -> %s (online, the Pod keeps running)\n", n, r.PVC, r.From.String(), r.To.String())
			n++
		}
		_, _ = fmt.Fprintf(w, "  %d. save the StatefulSet to a backup file\n", n)
		_, _ = fmt.Fprintf(w, "  %d. delete the StatefulSet with --cascade=orphan (the Pods and PVCs stay)\n", n+1)
		_, _ = fmt.Fprintf(w, "  %d. create it again from the backup with the new sizes (it takes the Pods back)\n", n+2)
	}
	for _, n := range p.Notes {
		_, _ = fmt.Fprintf(w, "  note: %s\n", n)
	}
}
