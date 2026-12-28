//go:build linux || darwin

package wordfence

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadFile_RejectsNamedPipe(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "feed.pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("creating named pipe: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, errs := ReadFile(ctx, noopLogger{}, path)
		result <- <-errs
	}()

	select {
	case err := <-result:
		if err == nil {
			t.Error("ReadFile accepted a named pipe")
		}
	case <-ctx.Done():
		t.Fatal("ReadFile blocked on a named pipe with no writer")
	}
}

func TestReadFile_Symlink(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "feed.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	rc, errc := ReadFile(t.Context(), noopLogger{}, link)
	if _, ok := <-rc; ok {
		t.Error("empty feed produced a record")
	}
	if err := <-errc; err != nil {
		t.Errorf("ReadFile failed on regular file symlink: %v", err)
	}
}
