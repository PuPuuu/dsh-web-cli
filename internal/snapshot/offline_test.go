package snapshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineCopyIdentity(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, dir := range []string{src, dst} {
		put(t, dir, "profile/database.sqlite", "opaque")
		put(t, dir, "profile/database.sqlite-wal", "wal")
	}
	if err := VerifyOffline(t.Context(), src, dst); err != nil {
		t.Fatal(err)
	}
	if err := VerifyOffline(t.Context(), src, src); err == nil {
		t.Fatal("源本身不能是冷备份")
	}
	put(t, dst, "profile/database.sqlite-wal", "bad")
	if err := VerifyOffline(t.Context(), src, dst); err == nil {
		t.Fatal("同长度篡改未检出")
	}
	put(t, dst, "profile/database.sqlite-wal", "wal")
	put(t, dst, "extra", "x")
	if err := VerifyOffline(t.Context(), src, dst); err == nil {
		t.Fatal("未检测到多余文件")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := VerifyOffline(ctx, src, dst); !errors.Is(err, context.Canceled) {
		t.Fatal("未响应取消")
	}
}

func TestOfflineCopyRejectsHardLink(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "shared", "data")
	if err := os.Link(filepath.Join(src, "shared"), filepath.Join(dst, "shared")); err != nil {
		t.Fatal(err)
	}
	if VerifyOffline(t.Context(), src, dst) == nil {
		t.Fatal("共享 inode 不是独立副本")
	}
}
