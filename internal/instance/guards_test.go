package instance

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateRoots(t *testing.T) {
	home := isolated(t)
	c, _, err := Load("")
	if err != nil || filepath.Base(c.Root) != "dsh-web-cli-go" {
		t.Fatalf("新旧根目录未隔离：%v", err)
	}
	for _, key := range []string{"DSH_WEB_HOME", "DSH_WEB_DSH_HOME"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, filepath.Join(home, ".dsh", "new"))
			if _, _, err := Load(""); err == nil {
				t.Fatal("不应使用桌面目录")
			}
		})
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := EmptyOrMissing(dir); err == nil {
		t.Fatal("不应接受非私有目录")
	}
}

func TestImmutableConfig(t *testing.T) {
	isolated(t)
	c, _, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(c.Root, 0700); err != nil {
		t.Fatal(err)
	}
	c.Profile = "other"
	c.Node = "/opt/node"
	if err := CreateJSON(c.File(), c); err != nil {
		t.Fatal(err)
	}
	if err := CreateJSON(c.File(), Config{}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("应拒绝覆盖：%v", err)
	}
	if _, _, err := Load(""); err == nil {
		t.Fatal("不能通过已保存配置启用其他 profile")
	}
}
