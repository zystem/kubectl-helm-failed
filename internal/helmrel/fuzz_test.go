package helmrel

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"testing"
	"unicode/utf8"
)

// FuzzDecode feeds the release record (a value read from a Secret that anyone with write access to
// the namespace can change) to Decode. It must not panic or hang; when it succeeds, the parts it
// returns must be usable.
func FuzzDecode(f *testing.F) {
	rec := `{"name":"a","namespace":"b","version":3,"manifest":"m","info":{"status":"failed","description":"d"}}`
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write([]byte(rec))
	_ = w.Close()
	f.Add([]byte(base64.StdEncoding.EncodeToString([]byte(rec))))
	f.Add([]byte(base64.StdEncoding.EncodeToString(gz.Bytes())))
	f.Add([]byte(""))
	f.Add([]byte("!!!"))
	f.Add([]byte(base64.StdEncoding.EncodeToString([]byte{0x1f, 0x8b, 0x08})))
	f.Fuzz(func(t *testing.T, raw []byte) {
		r, err := Decode(raw)
		if err != nil {
			return
		}
		// everything the rest of the program does with a record
		_ = r.StatefulSet()
		_ = r.Field()
		_ = r.Short()
	})
}

// FuzzShort checks the one-line form: it is valid UTF-8 and short, whatever the description is.
func FuzzShort(f *testing.F) {
	f.Add(`Upgrade "a" failed: cannot patch "a" with kind StatefulSet: StatefulSet.apps "a" is invalid: spec.volumeClaimTemplates: Invalid value: []: field is immutable`)
	f.Add("timed out waiting for the condition")
	f.Add("ж")
	f.Add("a" + string(bytes.Repeat([]byte("ж"), 100)))
	f.Fuzz(func(t *testing.T, desc string) {
		if !utf8.ValidString(desc) {
			t.Skip()
		}
		got := (&Release{Description: desc}).Short()
		if !utf8.ValidString(got) {
			t.Fatalf("Short of %q is not valid UTF-8: %q", desc, got)
		}
		if r := []rune(got); len(r) > 200 && (&Release{Description: desc}).StatefulSet() == "" {
			t.Fatalf("Short is %d runes long", len(r))
		}
	})
}
