// Package helmrel reads Helm 3 release records from the Secrets where Helm keeps them.
package helmrel

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// maxRecord is the largest decoded release record we accept (Helm itself is limited by the 1 MiB of a Secret).
const maxRecord = 64 << 20

// Release is the part of a Helm release record this tool needs.
type Release struct {
	Name        string
	Namespace   string
	Version     int
	Status      string
	Description string
	Manifest    string
}

type record struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Version   int    `json:"version"`
	Manifest  string `json:"manifest"`
	Info      struct {
		Status      string `json:"status"`
		Description string `json:"description"`
	} `json:"info"`
}

// Decode reads the value of the "release" key of a Helm release Secret: base64, gzip (if the
// gzip magic is there), JSON.
func Decode(raw []byte) (*Release, error) {
	b, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		return nil, fmt.Errorf("release record is not base64: %w", err)
	}
	if len(b) > 3 && b[0] == 0x1f && b[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("release record gzip: %w", err)
		}
		defer func() { _ = zr.Close() }()
		b, err = io.ReadAll(io.LimitReader(zr, maxRecord+1))
		if err != nil {
			return nil, fmt.Errorf("release record gzip: %w", err)
		}
		if len(b) > maxRecord {
			return nil, fmt.Errorf("release record is larger than %d bytes", maxRecord)
		}
	}
	var r record
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("release record JSON: %w", err)
	}
	return &Release{Name: r.Name, Namespace: r.Namespace, Version: r.Version,
		Status: r.Info.Status, Description: r.Info.Description, Manifest: r.Manifest}, nil
}

var patchRe = regexp.MustCompile(`cannot patch "([^"]+)" with kind StatefulSet`)

// StatefulSet returns the name of the StatefulSet Helm failed to patch, or "" when the failure
// is something else (for example an image that cannot be pulled).
func (r *Release) StatefulSet() string {
	if m := patchRe.FindStringSubmatch(r.Description); m != nil {
		return m[1]
	}
	return ""
}

var fieldRe = regexp.MustCompile(`is invalid: ([^:]+): (?:Invalid value|Forbidden|Unsupported value|Required value)`)

// Field returns the field that the API server named in the error ("spec.volumeClaimTemplates"), or "".
// Helm keeps only the text of the error, so this is read from the text. It is a hint for a person:
// the tool decides by comparing the objects, never by this.
func (r *Release) Field() string {
	if m := fieldRe.FindStringSubmatch(r.Description); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// Short is the one-line form of the failure: the StatefulSet and the field, without the dump of
// the object that Kubernetes puts in the message. The full text is Description.
func (r *Release) Short() string {
	if sts := r.StatefulSet(); sts != "" {
		if f := r.Field(); f != "" {
			return fmt.Sprintf("StatefulSet %s refused: %s is immutable", sts, f)
		}
		return fmt.Sprintf("StatefulSet %s refused the patch", sts)
	}
	d := strings.Join(strings.Fields(r.Description), " ")
	if r := []rune(d); len(r) > 120 {
		d = string(r[:120]) + "..."
	}
	return d
}

// ListFailed returns the releases whose newest revision is "failed", in namespace ns ("" is all).
// A release that a later revision has repaired is not listed.
func ListFailed(ctx context.Context, cs kubernetes.Interface, ns string) ([]*Release, error) {
	failed, err := cs.CoreV1().Secrets(ns).List(ctx, metav1.ListOptions{LabelSelector: "owner=helm,status=failed"})
	if err != nil {
		return nil, fmt.Errorf("list release secrets: %w", err)
	}
	seen := map[string]bool{}
	var out []*Release
	for i := range failed.Items {
		s := &failed.Items[i]
		key := s.Namespace + "/" + s.Labels["name"]
		if seen[key] {
			continue
		}
		seen[key] = true
		all, err := cs.CoreV1().Secrets(s.Namespace).List(ctx, metav1.ListOptions{
			LabelSelector: "owner=helm,name=" + s.Labels["name"]})
		if err != nil {
			return nil, fmt.Errorf("list revisions of %s: %w", key, err)
		}
		if len(all.Items) == 0 {
			continue
		}
		newest := &all.Items[0]
		for j := range all.Items {
			if labelVersion(&all.Items[j]) > labelVersion(newest) {
				newest = &all.Items[j]
			}
		}
		if newest.Labels["status"] != "failed" {
			continue
		}
		rel, err := Decode(newest.Data["release"])
		if err != nil {
			return nil, fmt.Errorf("%s revision %s: %w", key, newest.Labels["version"], err)
		}
		out = append(out, rel)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func labelVersion(s interface{ GetLabels() map[string]string }) int {
	n, _ := strconv.Atoi(s.GetLabels()["version"])
	return n
}
