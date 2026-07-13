package snapshot

import (
	"bytes"
	"testing"
)

func FuzzDecode(f *testing.F) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		f.Fatal(err)
	}
	valid, err := Marshal(sealed)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid)
	f.Add([]byte(`{"apiVersion":"queueflight.dev/v1alpha1"}`))
	f.Add([]byte("not-json"))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Decode(bytes.NewReader(data))
	})
}
