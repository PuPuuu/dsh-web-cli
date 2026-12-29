package dsh

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

func TestEngines(t *testing.T) {
	for v, ok := range map[string]bool{"v24.22.3": true, "24.22.2": false, "24.23.0": true, "25.99.0": false, "26.13.0": false, "26.13.1": true, "27.0.0": true, "24.22": false, "v26.13.1-rc.1": false} {
		if NodeVersionOK(v) != ok {
			t.Errorf("Node 判断错误：%s", v)
		}
	}
}
func TestStorage(t *testing.T) {
	c := instance.Config{Data: t.TempDir(), Version: instance.Pin}
	dir := filepath.Join(c.Data, "storages")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"workspace", "schedule"} {
		p := filepath.Join(dir, name+".json")
		for _, v := range []int{2, 3, 4} {
			data := fmt.Sprintf(`{"unit":{"name":%q,"version":%d},"tables":{"workspaces":{"demo":{"title":"demo"}}}}`, name, v)
			if err := os.WriteFile(p, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			for _, target := range verified {
				c.Version = target
				ok := v == 2 || v == 3 && target != instance.Pin
				if err := DataCheck(c); (err == nil) != ok {
					t.Fatalf("%s v%d -> %s: %v", name, v, target, err)
				}
			}
		}
		if err := os.WriteFile(p, []byte(fmt.Sprintf(`{"unit":{"name":%q,"version":2}}{}`, name)), 0600); err != nil {
			t.Fatal(err)
		}
		if DataCheck(c) == nil {
			t.Fatal("不应忽略尾随内容")
		}
		if err := os.WriteFile(p, []byte(`{`), 0600); err != nil {
			t.Fatal(err)
		}
		if DataCheck(c) == nil {
			t.Fatal("不能忽略损坏的存储")
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}
func TestEntryRejectsExternalTarget(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "runtime")
	pkg := filepath.Join(root, "node_modules", Package)
	if err := os.MkdirAll(filepath.Join(pkg, "lib"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"@deepseek-ai/dsh","version":"0.3.0-rc.5","bin":{"dsh":"lib/bin.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(base, "other")
	if err := os.WriteFile(other, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(pkg, "lib", "bin.js")); err != nil {
		t.Fatal(err)
	}
	if _, err := Entry(root, instance.Pin); err == nil {
		t.Fatal("入口不得超出 runtime")
	}
}
func TestOfflineChannel(t *testing.T) {
	if v, err := Target(t.Context(), "stable"); err != nil || v != instance.Pin {
		t.Fatal(v, err)
	}
	if _, err := Target(t.Context(), "unknown"); err == nil {
		t.Fatal("不接受未知通道")
	}
	t.Setenv("DSH_WEB_REGISTRY", "http://localhost")
	if _, err := Registry(); err == nil {
		t.Fatal("不接受任意 registry")
	}
}
