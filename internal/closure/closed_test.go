package closure_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

func TestNew_CommittedList(t *testing.T) {
	t.Parallel()
	if _, err := closure.New("../../data/roots/closed/plugins.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestNew_EmptyList(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "plugins.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := closure.New(path); err == nil {
		t.Fatal("expected an error for an empty plugin list")
	}
}
