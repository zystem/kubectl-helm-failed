package fix

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

// Options of Execute.
type Options struct {
	// BackupDir receives the backup of the StatefulSet (mode 0600). Required.
	BackupDir string
	// Timeout is the longest wait for each step that waits. Zero means 10 minutes.
	Timeout time.Duration
	// PollInterval is the pause between checks. Zero means 2 seconds.
	PollInterval time.Duration
	// WaitReady waits until all replicas of the new StatefulSet are ready.
	WaitReady bool
	// Out receives progress lines. Nil discards them.
	Out io.Writer
}

func (o *Options) defaults() {
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Minute
	}
	if o.PollInterval == 0 {
		o.PollInterval = 2 * time.Second
	}
	if o.Out == nil {
		o.Out = io.Discard
	}
}

// Execute does the plan: expand the PVCs, save the live StatefulSet, delete it with
// --cascade=orphan, create it again with the new sizes.
func Execute(ctx context.Context, cs kubernetes.Interface, p *Plan, o Options) error {
	o.defaults()
	if o.BackupDir == "" {
		return errors.New("backup directory is not set")
	}
	ns, name := p.Namespace, p.StatefulSet

	for _, r := range p.Resizes {
		_, _ = fmt.Fprintf(o.Out, "expanding PVC %s to %s\n", r.PVC, r.To.String())
		patch := fmt.Sprintf(`{"spec":{"resources":{"requests":{"storage":%q}}}}`, r.To.String())
		if _, err := cs.CoreV1().PersistentVolumeClaims(ns).Patch(ctx, r.PVC, types.MergePatchType, []byte(patch), metav1.PatchOptions{}); err != nil {
			return fmt.Errorf("expand PVC %s: %w", r.PVC, err)
		}
	}
	for _, r := range p.Resizes {
		r := r
		err := poll(ctx, o, func(ctx context.Context) (bool, error) {
			c, err := cs.CoreV1().PersistentVolumeClaims(ns).Get(ctx, r.PVC, metav1.GetOptions{})
			if err != nil {
				return false, err
			}
			got := c.Status.Capacity[corev1.ResourceStorage]
			return got.Cmp(r.To) >= 0, nil
		})
		if err != nil {
			return fmt.Errorf("wait for PVC %s to reach %s: %w", r.PVC, r.To.String(), err)
		}
		_, _ = fmt.Fprintf(o.Out, "PVC %s is %s\n", r.PVC, r.To.String())
	}

	if !p.TemplatesDiffer() {
		_, _ = fmt.Fprintln(o.Out, "the volumeClaimTemplates already have the new sizes: the StatefulSet is not touched")
		return nil
	}

	// The backup is taken from the live object: it carries the annotations and the label Helm
	// needs to accept the StatefulSet as its own.
	live, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get StatefulSet %s/%s: %w", ns, name, err)
	}
	sts := cleaned(live)
	data, err := yaml.Marshal(sts)
	if err != nil {
		return fmt.Errorf("encode StatefulSet: %w", err)
	}
	path, err := writeBackup(o.BackupDir, ns, name, data)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "backup of the StatefulSet: %s\n", path)

	for i := range sts.Spec.VolumeClaimTemplates {
		t := &sts.Spec.VolumeClaimTemplates[i]
		if d, ok := p.Desired[t.Name]; ok {
			if t.Spec.Resources.Requests == nil {
				t.Spec.Resources.Requests = corev1.ResourceList{}
			}
			t.Spec.Resources.Requests[corev1.ResourceStorage] = d
		}
	}

	orphan := metav1.DeletePropagationOrphan
	_, _ = fmt.Fprintf(o.Out, "deleting StatefulSet %s/%s (--cascade=orphan)\n", ns, name)
	if err := cs.AppsV1().StatefulSets(ns).Delete(ctx, name, metav1.DeleteOptions{PropagationPolicy: &orphan}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete StatefulSet %s/%s: %w (backup: %s)", ns, name, err, path)
	}
	err = poll(ctx, o, func(ctx context.Context) (bool, error) {
		_, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		return fmt.Errorf("wait for StatefulSet %s/%s to go away: %w\nthe backup is %s; when it is gone run: kubectl create -f %s (with the new sizes)", ns, name, err, path, path)
	}

	_, _ = fmt.Fprintf(o.Out, "creating StatefulSet %s/%s with the new sizes\n", ns, name)
	if _, err := cs.AppsV1().StatefulSets(ns).Create(ctx, sts, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("create StatefulSet %s/%s: %w\nthe StatefulSet is deleted, its Pods and PVCs are still there.\nthe backup is %s (it has the OLD sizes: change the storage requests in volumeClaimTemplates to the new ones first), then run:\n  kubectl create -f %s",
			ns, name, err, path, path)
	}

	if o.WaitReady {
		want := int32(1)
		if sts.Spec.Replicas != nil {
			want = *sts.Spec.Replicas
		}
		err := poll(ctx, o, func(ctx context.Context) (bool, error) {
			s, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return false, err
			}
			return s.Status.ReadyReplicas >= want, nil
		})
		if err != nil {
			return fmt.Errorf("wait for %d ready replicas of StatefulSet %s/%s: %w", want, ns, name, err)
		}
		_, _ = fmt.Fprintf(o.Out, "StatefulSet %s/%s has %d ready replicas\n", ns, name, want)
	}
	return nil
}

// cleaned returns a copy of the live StatefulSet that the API accepts for create: the fields that
// the server sets are removed, the rest (annotations, labels, ownership metadata of Helm) stays.
func cleaned(live *appsv1.StatefulSet) *appsv1.StatefulSet {
	s := live.DeepCopy()
	s.TypeMeta = metav1.TypeMeta{APIVersion: "apps/v1", Kind: "StatefulSet"}
	s.Status = appsv1.StatefulSetStatus{}
	s.UID = ""
	s.ResourceVersion = ""
	s.CreationTimestamp = metav1.Time{}
	s.Generation = 0
	s.ManagedFields = nil
	s.DeletionTimestamp = nil
	s.DeletionGracePeriodSeconds = nil
	return s
}

func writeBackup(dir, ns, name string, data []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("backup directory: %w", err)
	}
	file := fmt.Sprintf("%s_%s_%s.yaml", ns, name, time.Now().UTC().Format("20060102T150405Z"))
	path := filepath.Join(dir, file)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the directory is the user's own choice (--backup-dir); the file name is built from a namespace and a name, and O_EXCL refuses an existing file
	if err != nil {
		return "", fmt.Errorf("backup file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("backup file: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("backup file: %w", err)
	}
	return path, nil
}

// poll calls f until it returns true, an error, or the timeout is over.
func poll(ctx context.Context, o Options, f func(context.Context) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	for {
		ok, err := f(ctx)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out after %s", o.Timeout)
		case <-time.After(o.PollInterval):
		}
	}
}
