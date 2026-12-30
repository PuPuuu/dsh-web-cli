package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

func TestExistingOfficialHome(t *testing.T) {
	old := testInstance(t)
	t.Setenv("DSH_WEB_HOME", filepath.Join(os.Getenv("HOME"), "new"))
	t.Setenv("DSH_WEB_PORT", fmt.Sprint(old.Port))
	c, _, err := instance.Load("")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(filepath.Dir(c.Root), "cold")
	for _, p := range []string{c.Data, backup} {
		put(t, filepath.Join(p, "profiles", "desktop", "package.json"), `{"dependencies":{},"dsh":{"profile":{"bundles":["@deepseek-ai/dsh-base","@deepseek-ai/dsh-web-app","@deepseek-ai/dsh-desktop-host"]}}}`)
		put(t, filepath.Join(p, "sessions", "test"), "before")
	}
	// 测试程序代替 Node 的版本探针；预检只查配套 npm 路径，不执行安装。
	fakeNode := filepath.Join(filepath.Dir(c.Root), "runtime", "bin", "node")
	if err := os.MkdirAll(filepath.Dir(fakeNode), 0700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(old.Node)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeNode, b, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(filepath.Dir(c.Root), "runtime", "lib/node_modules/npm/bin/npm-cli.js"), "")
	t.Setenv("DSH_WEB_NODE", fakeNode)
	info := jsonCall(t, 1, "doctor", "--json")["data"].(map[string]any)
	if info["uses_official_home"] != true || info["issues"].([]any)[0] != "existing_home" {
		t.Fatal("existing history not reported")
	}
	if jsonCall(t, 1, "install", "--json")["error"].(map[string]any)["code"] != "existing_home" {
		t.Fatal("installation did not protect existing data")
	}
	base := []string{"adopt", "--from", c.Data, "--source-version", instance.Pin, "--backup", backup}
	plan := func(code int, args ...string) {
		t.Helper()
		jsonCall(t, code, append(append([]string{}, base...), args...)...)
	}
	plan(2, "--dry-run", "--json")
	plan(2, "--confirm-stopped=false", "--apply", "--json")
	plan(2, "--confirm-stopped", "--dry-run", "--apply", "--json")
	plan(0, "--confirm-stopped", "--dry-run", "--json")
	ln, err := net.Listen("tcp4", c.Address())
	if err != nil {
		t.Fatal(err)
	}
	plan(1, "--confirm-stopped", "--apply", "--json")
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_WEB_VERSION", "0.4.0-rc.2")
	plan(1, "--confirm-stopped", "--dry-run", "--json")
	t.Setenv("DSH_WEB_VERSION", "")
	put(t, filepath.Join(c.Data, "sessions", "test"), "after!")
	plan(1, "--confirm-stopped", "--apply", "--json")
	put(t, filepath.Join(backup, "sessions", "test"), "after!")
	for _, p := range []string{backup, c.Data} {
		put(t, filepath.Join(p, "storages/workspace.json"), `{"unit":{"name":"workspace","version":3}}`)
	}
	plan(1, "--confirm-stopped", "--apply", "--json")
	for _, p := range []string{backup, c.Data} {
		put(t, filepath.Join(p, "storages/workspace.json"), `{"unit":{"name":"workspace","version":2}}`)
		if err := os.Symlink("test", filepath.Join(p, "sessions", "external")); err != nil {
			t.Fatal(err)
		}
	}
	plan(1, "--confirm-stopped", "--dry-run", "--json")
	for _, p := range []string{c.Root, c.Owner(), c.ProfilePath()} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("unexpected write %s", p)
		}
	}
}
