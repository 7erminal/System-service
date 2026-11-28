package observability

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestGatewaySourcePin(t *testing.T) {
	// Obtained independently from the pinned GitHub contents API, not regenerated
	// by the test. Changing a digest requires an explicitly reviewed upstream pin.
	root := "../../third_party/go-common"
	expected := map[string]string{
		"go.mod":              "e10300ac64833c11c7ae4a8c82af65d44f3c5dfd2cf36d9e430b4c15de4d5908",
		"trace/trace.go":      "f0b64d94455e6987b27c5128c297faa3d348881738c156b4d3668e417c19035b",
		"trace/trace_test.go": "240d88110b538ee6ab755b580c8dad18a96086bfb6ba4977c21d58a2cfeb2433",
	}
	for name, want := range expected {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != want {
			t.Errorf("immutable gateway source edited: %s; got %s, want %s", name, got, want)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "trace"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, ok := expected["trace/"+entry.Name()]; !ok {
			t.Errorf("unexpected addition to immutable trace package: %s", entry.Name())
		}
	}
}
