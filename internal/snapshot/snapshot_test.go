package snapshot

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte(content), 0600))
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("不应留下 %q：%v", path, err)
	}
}

func digestOf(t *testing.T, dir string, runtime bool) string {
	t.Helper()
	digest, err := Digest(t.Context(), dir, runtime)
	must(t, err)
	return digest
}

func TestCopyData(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	put(t, src, ".dsh-web-cli-owner.json", "owner")
	put(t, src, ".dsh-web-cli-active/lock.db", "lease")
	put(t, src, ".hidden/.dsh-web-cli-owner.json", "nested")
	put(t, src, ".hidden/.dsh-web-cli-active", "nested")
	put(t, src, "empty", "")
	put(t, src, "bin/tool", "bin")
	put(t, src, "a:\n数据", strings.Repeat("x\x00y", 50000))
	must(t, os.Mkdir(filepath.Join(src, "empty-dir"), 0755))
	must(t, os.Chmod(filepath.Join(src, "bin/tool"), 0755))
	must(t, os.Chmod(filepath.Join(src, "empty"), 0644))
	want := digestOf(t, src, false)
	got, err := Copy(t.Context(), src, dst, false)
	must(t, err)
	if raw, err := hex.DecodeString(got); err != nil || len(raw) != 32 || got != want || got != digestOf(t, dst, false) {
		t.Fatal("源、复制流和副本的 SHA-256 不一致")
	}
	for _, path := range []string{".dsh-web-cli-owner.json", ".dsh-web-cli-active"} {
		absent(t, filepath.Join(dst, path))
	}
	for name, mode := range map[string]os.FileMode{
		".": 0700, "bin": 0700, "empty-dir": 0700, "bin/tool": 0700, "empty": 0600,
		".hidden/.dsh-web-cli-owner.json": 0600, ".hidden/.dsh-web-cli-active": 0600, "a:\n数据": 0600,
	} {
		info, err := os.Stat(filepath.Join(dst, name))
		must(t, err)
		if info.Mode().Perm() != mode {
			t.Fatalf("%q 权限：%o", name, info.Mode().Perm())
		}
	}
	put(t, src, ".dsh-web-cli-owner.json", "changed")
	if digestOf(t, src, false) != want {
		t.Fatal("管理文件不应影响数据摘要")
	}
	for _, change := range []func() error{
		func() error { return os.Chmod(filepath.Join(dst, "bin/tool"), 0600) },
		func() error { return os.WriteFile(filepath.Join(dst, "bin/tool"), []byte("new"), 0600) },
		func() error { return os.Truncate(filepath.Join(dst, "bin/tool"), 2) },
		func() error { return os.Rename(filepath.Join(dst, "empty-dir"), filepath.Join(dst, "renamed")) },
	} {
		before := digestOf(t, dst, false)
		must(t, change())
		if digestOf(t, dst, false) == before || digestOf(t, src, false) != want {
			t.Fatal("副本变动未被检出或影响了源")
		}
	}
}

func TestRuntimeLinks(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	put(t, src, ".dsh-web-cli-owner.json", "runtime")
	put(t, src, ".dsh-web-cli-active/lock.db", "runtime")
	put(t, src, "pkg/tool", "tool")
	put(t, src, "pkg/other", "tool")
	must(t, os.Mkdir(filepath.Join(src, ".bin"), 0700))
	must(t, os.Symlink("../pkg/tool", filepath.Join(src, ".bin/tool")))
	must(t, os.Symlink(".bin/tool", filepath.Join(src, "alias")))
	got, err := Copy(t.Context(), src, dst, true)
	must(t, err)
	for _, name := range []string{".dsh-web-cli-owner.json", ".dsh-web-cli-active/lock.db", "alias"} {
		_, err := os.Stat(filepath.Join(dst, name))
		must(t, err)
	}
	link := filepath.Join(dst, ".bin/tool")
	target, err := os.Readlink(link)
	must(t, err)
	if target != "../pkg/tool" {
		t.Fatal("未保留 npm 相对链接")
	}
	must(t, os.Remove(link))
	must(t, os.Symlink("../pkg/other", link))
	if digestOf(t, dst, true) == got {
		t.Fatal("改指相同内容的另一个文件未改变摘要")
	}
}

func TestRejectedEntries(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		runtime      bool
	}{
		{"data-link", "file", false}, {"absolute", "", true}, {"escape", "../outside", true},
		{"reenter", "../src/file", true}, {"broken", "missing", true}, {"cycle", "bad", true},
		{"indirect", "sub/up/../outside", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			src, dst := filepath.Join(base, "src"), filepath.Join(base, "copy")
			put(t, src, "file", "ok")
			put(t, base, "outside", "private")
			bad := filepath.Join(src, "bad")
			switch tc.name {
			case "absolute":
				must(t, os.Symlink(filepath.Join(src, "file"), bad))
			default:
				if tc.name == "indirect" {
					must(t, os.Mkdir(filepath.Join(src, "sub"), 0700))
					must(t, os.Symlink("..", filepath.Join(src, "sub/up")))
				}
				must(t, os.Symlink(tc.target, bad))
			}
			assertRejected(t, src, dst, tc.runtime, "bad")
		})
	}
}

func assertRejected(t *testing.T, src, dst string, runtime bool, name string) {
	t.Helper()
	check := func(digest string, err error) {
		t.Helper()
		if digest != "" || err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "private") {
			t.Fatalf("应拒绝并定位到 %q，且不输出内容", name)
		}
	}
	check(Digest(t.Context(), src, runtime))
	check(Copy(t.Context(), src, dst, runtime))
	absent(t, dst)
}

func TestRejectDatabases(t *testing.T) {
	for name, content := range map[string]string{
		"queue.DB": "", "store.sqlite3": "", "store-wal": "", "store-shm": "", "store-journal": "",
		"renamed": "SQLite format 3\x00", "log": "\x37\x7f\x06\x82", "rollback": "\xd9\xd5\x05\xf9\x20\xa1\x63\xd7",
	} {
		t.Run(name, func(t *testing.T) {
			src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
			put(t, src, "nested/"+name, content+"private")
			assertRejected(t, src, dst, false, "nested/"+name)
		})
	}
}

func TestRelativeEmptyTree(t *testing.T) {
	t.Chdir(t.TempDir())
	must(t, os.Mkdir("src", 0700))
	got, err := Copy(t.Context(), "src", "copy/", false)
	must(t, err)
	if got != digestOf(t, "copy", false) {
		t.Fatal("空目录摘要不一致")
	}
}

func TestNoOverwriteOrOverlap(t *testing.T) {
	base := t.TempDir()
	src, dst := filepath.Join(base, "src"), filepath.Join(base, "existing")
	put(t, src, "sub/file", "source")
	put(t, dst, "file", "original")
	alias := filepath.Join(base, "alias")
	must(t, os.Symlink(filepath.Join(src, "sub"), alias))
	must(t, os.Symlink("missing", filepath.Join(base, "broken")))
	before := digestOf(t, dst, false)
	for _, path := range []string{src, dst, filepath.Join(dst, "file"), filepath.Join(base, "broken")} {
		if _, err := Copy(t.Context(), src, path, true); !errors.Is(err, os.ErrExist) {
			t.Fatalf("未独占创建 %q：%v", path, err)
		}
	}
	must(t, os.Symlink(dst, filepath.Join(src, "out")))
	for _, path := range []string{filepath.Join(src, "sub/copy"), filepath.Join(alias, "copy"), alias + "/../copy", filepath.Join(src, "out/copy")} {
		if err := checkDestination(src, path); err == nil {
			t.Fatalf("未在复制前拒绝嵌套目标 %q", path)
		}
	}
	if _, err := Digest(t.Context(), alias, true); err == nil {
		t.Fatal("源根目录不可为软链")
	}
	if digestOf(t, dst, false) != before {
		t.Fatal("修改了已有目标")
	}
	absent(t, filepath.Join(src, "sub/copy"))
	absent(t, filepath.Join(src, "copy"))
}

// 在下一次检查取消信号时插入变动，避免依赖调度或定时等待。
type onProgress struct {
	context.Context
	check func()
}

func (c onProgress) Err() error {
	c.check()
	return c.Context.Err()
}

func TestCopyRechecksAndCancels(t *testing.T) {
	for _, which := range []string{"src", "dst", "cancel"} {
		t.Run(which, func(t *testing.T) {
			src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
			put(t, src, "file", strings.Repeat("a", 128*1024))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			triggered := false
			progress := onProgress{ctx, func() {
				if triggered {
					return
				}
				info, err := os.Stat(filepath.Join(dst, "file"))
				if err != nil || info.Size() == 0 {
					return
				}
				if which == "cancel" {
					cancel()
				} else if info.Size() == 128*1024 {
					dir := src
					if which == "dst" {
						dir = dst
					}
					put(t, dir, "file", strings.Repeat("b", 128*1024))
				} else {
					return
				}
				triggered = true
			}}
			got, err := Copy(progress, src, dst, false)
			if !triggered || err == nil || got != "" || (which == "cancel" && !errors.Is(err, context.Canceled)) {
				t.Fatalf("未检测到 %s：%v", which, err)
			}
			absent(t, dst)
			cancel()
			if _, err := Digest(ctx, src, false); !errors.Is(err, context.Canceled) {
				t.Fatalf("Digest 忽略了取消：%v", err)
			}
		})
	}
}

func TestStreamLength(t *testing.T) {
	for _, size := range []int64{2, 4} {
		if err := stream(t.Context(), strings.NewReader("abc"), io.Discard, size, make([]byte, 2)); err == nil {
			t.Fatalf("未检出长度变化：%d", size)
		}
	}
}
