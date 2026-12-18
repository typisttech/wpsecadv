package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplacePublishesSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Replace(dir, func(stage *os.Root) error {
		return stage.WriteFile("core.json", []byte("[]"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "core.json" {
		t.Fatalf("got %v, want only core.json", entries)
	}
	got, err := os.ReadFile(filepath.Join(dir, "core.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "[]" {
		t.Errorf("got %q, want []", got)
	}
}

func TestWithLockUsesSiblingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "snapshot")
	otherDir := filepath.Join(t.TempDir(), "snapshot")

	err := WithLock(dir, func() error {
		assertLockFile(t, dir+".lock")
		return WithLock(otherDir, func() error {
			assertLockFile(t, otherDir+".lock")
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := WithLock(dir, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestPublishRestoresPreviousSnapshot(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("snapshot", 0o700); err != nil {
		t.Fatal(err)
	}
	tmp, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	dest, err := root.OpenRoot("snapshot")
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()
	if err := tmp.Mkdir("stage", 0o700); err != nil {
		t.Fatal(err)
	}
	staged, err := tmp.OpenRoot("stage")
	if err != nil {
		t.Fatal(err)
	}
	defer staged.Close()
	if err := tmp.Rename("stage", "moved"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(tmp.Name(), "previous")
	if err := publish(dest, staged, backup); err == nil {
		t.Fatal("expected missing stage to prevent publication")
	}
	if _, err := root.Stat("snapshot"); err != nil {
		t.Fatal(err)
	}
}

func assertLockFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("%s is not a regular file", path)
	}
}
