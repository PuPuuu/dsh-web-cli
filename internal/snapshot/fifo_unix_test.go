//go:build !windows

package snapshot

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestRejectFIFO(t *testing.T) {
	src := t.TempDir()
	must(t, syscall.Mkfifo(filepath.Join(src, "bad"), 0600))
	assertRejected(t, src, filepath.Join(t.TempDir(), "copy"), false, "bad")
}
