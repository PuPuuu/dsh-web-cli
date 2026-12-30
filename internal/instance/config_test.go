package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func isolated(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", "")
	for _, k := range []string{"HOME", "PROFILE", "PORT", "DSH_HOME", "VERSION"} {
		t.Setenv("DSH_WEB_"+k, "")
	}
	return home
}
func TestConfigPaths(t *testing.T) {
	home := isolated(t)
	root := filepath.Join(home, "独立 实例")
	t.Setenv("DSH_WEB_HOME", root)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	c, installed, err := Load("")
	if err != nil || installed || c.Data != filepath.Join(filepath.Dir(c.Root), ".dsh") || c.Port != 3080 {
		t.Fatalf("%+v %v %v", c, installed, err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("读取配置不应创建目录")
	}
	for _, data := range []string{root, home, "/", "relative", filepath.Join(root, "runtime.previous", "data"), filepath.Join(root, "x", "..", "runtime"), filepath.Join(root, "run")} {
		t.Setenv("DSH_WEB_DSH_HOME", data)
		if _, _, err := Load(""); err == nil {
			t.Errorf("接受了重叠目录 %s", data)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(filepath.Join(root, "runtime"), alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_WEB_DSH_HOME", filepath.Join(alias, "future"))
	if _, _, err := Load(""); err == nil {
		t.Fatal("未拒绝软链指向的 runtime")
	}
}
func TestConfigPersistAndConflict(t *testing.T) {
	isolated(t)
	c, _, err := Load("17789")
	if err != nil {
		t.Fatal(err)
	}
	c.Node = "/opt/node"
	if err := os.MkdirAll(c.Root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := CreateJSON(c.File(), c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(c.File())
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatal("配置权限不正确")
	}
	got, installed, err := Load("")
	if err != nil || !installed || got != c {
		t.Fatalf("%v %+v", err, got)
	}
	for k, v := range map[string]string{"PORT": "17790", "PROFILE": "other", "VERSION": "0.4.0-rc.1", "DSH_HOME": filepath.Join(c.Root, "..", "new")} {
		t.Run(k, func(t *testing.T) {
			t.Setenv("DSH_WEB_"+k, v)
			if _, _, err := Load(""); err == nil {
				t.Fatal("配置漂移必须报错")
			}
		})
	}
}
func TestInvalidInputs(t *testing.T) {
	isolated(t)
	for _, p := range []string{"0", "65536", "22", "1e4", "abc"} {
		if _, _, err := Load(p); err == nil {
			t.Errorf("接受了 %s", p)
		}
	}
	for _, name := range []string{"desktop", "Desktop", "../web", "-bad"} {
		t.Setenv("DSH_WEB_PROFILE", name)
		if _, _, err := Load(""); err == nil {
			t.Errorf("接受了 %s", name)
		}
	}
}
