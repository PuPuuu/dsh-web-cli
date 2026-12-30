package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// PATH 只含临时目录，即使 mock 缺失也无法回退到宿主机工具。
func fixture(t *testing.T, platform string) registration {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("PATH", home)
	t.Setenv("MOCK_FAIL", "")
	t.Setenv("MOCK_CODE", "7")
	t.Setenv("MOCK_CHANGE", "")
	t.Setenv("MOCK_SECRET", "never-log-this")
	const mock = `#!/bin/sh
printf '%s|%s\n' "${0##*/}" "$*" >> "$HOME/calls"
printf '%s\n' "$MOCK_SECRET"
printf '%s\n' "$MOCK_SECRET" >&2
if [ -n "$MOCK_CHANGE" ]; then printf 'changed' > "$MOCK_CHANGE"; fi
if [ "$MOCK_FAIL" = "$1" ] || [ "$MOCK_FAIL" = "$2" ]; then exit "$MOCK_CODE"; fi
`
	for _, tool := range []string{"systemctl", "launchctl"} {
		if err := os.WriteFile(filepath.Join(home, tool), []byte(mock), 0700); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(home, `实例 &<"'\ %n $HOME`)
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	c := instance.Config{Schema: 1, Root: root, Data: filepath.Join(root, "data"), Profile: "web", Port: 17888, Version: instance.Pin, Node: filepath.Join(home, `node &<"'\ %i $HOME`, "node")}
	r, err := prepare(c, platform)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLifecycle(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			r := fixture(t, platform)
			calls := filepath.Join(os.Getenv("HOME"), "calls")
			var out bytes.Buffer
			manage := func(op string, apply bool) {
				t.Helper()
				if err := r.manage(t.Context(), op, apply, &out); err != nil {
					t.Fatal(err)
				}
			}
			manage("status", false)
			manage("install", false)
			if !absent(r.record()) || !absent(filepath.Dir(r.Unit)) || !absent(calls) {
				t.Fatal("预检有副作用")
			}
			manage("install", true)
			if err := r.check(); err != nil {
				t.Fatal(err)
			}
			installed := read(t, calls)
			if err := r.manage(t.Context(), "install", true, &out); err == nil {
				t.Fatal("重复安装应失败")
			}
			manage("remove", false)
			if read(t, calls) != installed || r.check() != nil {
				t.Fatal("重复安装或删除预检改变了服务")
			}
			manage("status", true)
			for _, text := range []string{read(t, r.record()), read(t, r.Unit), out.String()} {
				if strings.Contains(text, "never-log-this") || strings.Contains(text, "auto-upgrade") {
					t.Fatal("不应保存环境或配置自动更新")
				}
			}
			manage("remove", true)
			if !absent(r.Unit) || !absent(r.record()) || absent(r.Config.Root) {
				t.Fatal("注销范围错误")
			}
			name := filepath.Base(r.Unit)
			want := []string{"systemctl|--user daemon-reload", "systemctl|--user enable --now " + name,
				"systemctl|--user is-enabled --quiet " + name, "systemctl|--user is-active --quiet " + name,
				"systemctl|--user disable --now " + name}
			if platform == "darwin" {
				domain := fmt.Sprintf("gui/%d", os.Getuid())
				target := domain + "/" + strings.TrimSuffix(name, ".plist")
				want = []string{"launchctl|bootstrap " + domain + " " + r.Unit, "launchctl|kickstart " + target,
					"launchctl|print " + target, "launchctl|print " + target, "launchctl|bootout " + domain + " " + r.Unit}
			}
			if got := read(t, calls); got != strings.Join(want, "\n")+"\n" {
				t.Fatalf("原生命令不符：%s", got)
			}
		})
	}
}

func TestEscaping(t *testing.T) {
	r := fixture(t, "darwin")
	r.Binary = `/程序 &<"'\ %n $HOME/bin`
	plist, err := r.render()
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Args []string `xml:"dict>array>string"`
		Keys []string `xml:"dict>dict>key"`
		Vars []string `xml:"dict>dict>string"`
	}
	path := filepath.Dir(r.Config.Node) + ":/usr/bin:/bin:/usr/sbin:/sbin"
	if err := xml.Unmarshal([]byte(plist), &p); err != nil || !slices.Equal(p.Args, []string{r.Binary, "run", "--managed"}) ||
		!slices.Equal(p.Keys, []string{"DSH_WEB_HOME", "PATH"}) || !slices.Equal(p.Vars, []string{r.Config.Root, path}) || !strings.Contains(plist, "<key>RunAtLoad</key><true/>") {
		t.Fatalf("无效 plist：%v %+v", err, p)
	}
	r.Platform = "linux"
	r.Binary = `/程序 %i ${HOME}/bin`
	r.Config.Root = `/home/实例 &<"'\ %n $HOME`
	r.Config.Node = `/home/node &<"'\ %i $HOME/node`
	unit, err := r.render()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`Environment="DSH_WEB_HOME=/home/实例 &<\"'\\ %%n $HOME"`,
		`Environment="PATH=/home/node &<\"'\\ %%i $HOME:/usr/bin:/bin:/usr/sbin:/sbin"`,
		`ExecStart=":/程序 %%i ${HOME}/bin" run --managed`, `WantedBy=default.target`} {
		if !strings.Contains(unit, "\n"+line+"\n") {
			t.Fatalf("缺少 %s，实际 %s", line, unit)
		}
	}
	for _, node := range []string{"node", "/bin/a:b/node", "/bin/a\nExecStart=/node"} {
		r.Config.Node = node
		if _, err := r.render(); err == nil {
			t.Fatalf("未拒绝无效路径：%q", node)
		}
	}
}

func TestCheckManaged(t *testing.T) {
	r := fixture(t, runtime.GOOS)
	c := r.Config
	if CheckManaged(c) == nil {
		t.Fatal("未登记就允许托管启动")
	}
	if err := Manage(t.Context(), c, "install", true, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := CheckManaged(c); err != nil {
		t.Fatal(err)
	}
	c.Port++
	if CheckManaged(c) == nil {
		t.Fatal("配置不匹配仍被放行")
	}
	for _, field := range []*string{&r.Binary, &r.SHA256, &r.Unit} {
		old := *field
		*field += "-other"
		if r.check() == nil {
			t.Fatal("归属不匹配仍被放行")
		}
		*field = old
	}
	if err := os.WriteFile(r.Unit, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if CheckManaged(r.Config) == nil {
		t.Fatal("启动项被改动仍被放行")
	}
}

func TestRefuseUnownedOrChanged(t *testing.T) {
	for _, kind := range []string{"unowned", "unit", "record", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			r := fixture(t, "linux")
			if kind == "unowned" {
				if err := os.MkdirAll(filepath.Dir(r.Unit), 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				unit, err := r.render()
				if err != nil {
					t.Fatal(err)
				}
				if err := r.publish(unit); err != nil {
					t.Fatal(err)
				}
			}
			file := r.Unit
			if kind == "record" {
				file = r.record()
			}
			if kind == "symlink" {
				if err := os.Rename(file, file+".other"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(file+".other", file); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
			before := read(t, file)
			for _, op := range []string{"install", "remove", "status"} {
				if err := r.manage(t.Context(), op, true, io.Discard); err == nil {
					t.Fatalf("%s 不应通过", op)
				}
			}
			if read(t, file) != before || !absent(filepath.Join(os.Getenv("HOME"), "calls")) {
				t.Fatal("错误操作了非归属文件或调用原生工具")
			}
		})
	}
}

func TestNativeFailure(t *testing.T) {
	for _, tc := range []struct{ platform, start, query, stop string }{
		{"darwin", "kickstart", "print", "bootout"}, {"linux", "enable", "is-active", "disable"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			r := fixture(t, tc.platform)
			t.Setenv("MOCK_CODE", "7")
			for _, pair := range [][2]string{{"install", tc.start}, {"status", tc.query}, {"remove", tc.stop}} {
				t.Setenv("MOCK_FAIL", pair[1])
				err := r.manage(t.Context(), pair[0], true, io.Discard)
				if err == nil || !strings.Contains(err.Error(), "exit status 7") || strings.Contains(err.Error(), "never-log-this") || r.check() != nil {
					t.Fatalf("%s 失败应返回退出状态并保留记录：%v", pair[0], err)
				}
			}
			t.Setenv("MOCK_FAIL", "")
			if err := r.manage(t.Context(), "remove", true, io.Discard); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRemoveRechecksFiles(t *testing.T) {
	r := fixture(t, "linux")
	if err := r.manage(t.Context(), "install", true, io.Discard); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOCK_CHANGE", r.Unit)
	if err := r.manage(t.Context(), "remove", true, io.Discard); err == nil || read(t, r.Unit) != "changed" || absent(r.record()) {
		t.Fatal("注销期间文件被替换，应停止删除并保留记录")
	}
}

func TestUndoBootstrapFailure(t *testing.T) {
	r := fixture(t, "darwin")
	t.Setenv("MOCK_FAIL", "bootstrap")
	if err := r.manage(t.Context(), "install", true, io.Discard); err == nil || r.check() != nil {
		t.Fatal("bootstrap 失败应保留文件")
	}
	t.Setenv("MOCK_FAIL", "print")
	if err := r.manage(t.Context(), "remove", true, io.Discard); err == nil || r.check() != nil {
		t.Fatal("查询失败不能当作服务不存在")
	}
	t.Setenv("MOCK_CODE", "113")
	if err := r.manage(t.Context(), "remove", true, io.Discard); err != nil || !absent(r.Unit) || !absent(r.record()) {
		t.Fatalf("明确没有注册时应允许撤销：%v", err)
	}
}

func TestGuards(t *testing.T) {
	r := fixture(t, "linux")
	if _, err := prepare(r.Config, "windows"); err == nil {
		t.Fatal("不支持的平台应拒绝操作")
	}
	c := r.Config
	c.Root += "-2"
	if u, err := unitPath(c, "linux"); err != nil || u == r.Unit {
		t.Fatal("不同实例应有不同服务名")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(r.manage(ctx, "install", true, io.Discard), context.Canceled) || r.manage(t.Context(), "bad", true, io.Discard) == nil || !absent(r.record()) {
		t.Fatal("取消或未知命令不得写入")
	}
}
