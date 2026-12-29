package manager

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

func TestParseOnlyCurrentLoopbackURL(t *testing.T) {
	c := instance.Config{Port: 19999}
	o := output{c: c}
	for _, line := range []string{"dsh web: http://127.0.0.1:19998/?token=other", "dsh web: https://example.org/?token=other", "prefix dsh web: http://127.0.0.1:19999/?token=other"} {
		o.Write([]byte(line + "\n"))
	}
	if u, _ := o.snapshot(); u != "" {
		t.Fatal("不应返回其他端口或行内 URL")
	}
	o.Write([]byte("dsh web: http://127.0.0.1:19999/?to"))
	o.Write([]byte("ken=fixture_-1\r\n"))
	if u, _ := o.snapshot(); !strings.HasSuffix(u, "=fixture_-1") {
		t.Fatal("未正确合并分段输出")
	}
}
func TestOrphanLeaseBlocksOperations(t *testing.T) {
	c := instance.Config{Root: t.TempDir(), Data: t.TempDir(), Version: instance.Pin}
	if err := os.Mkdir(marker(c), 0700); err != nil {
		t.Fatal(err)
	}
	st, err := Inspect(t.Context(), c)
	if err == nil || st.State != "unknown" || errors.Is(err, ErrStopped) {
		t.Fatal("无法判定进程归属时不能当作已停止")
	}
	if Stop(t.Context(), c) == nil {
		t.Fatal("不应报告停止成功")
	}
	if _, err := os.Stat(marker(c)); err != nil {
		t.Fatal("不能清理未知租约")
	}
}
func TestInstallRejectsExistingDataBeforeNpm(t *testing.T) {
	t.Setenv("DSH_WEB_CHANNEL", "stable")
	t.Setenv("DSH_WEB_AUTOUPDATE", "0")
	t.Setenv("PATH", "")
	c := instance.Config{Root: filepath.Join(t.TempDir(), "manager"), Data: t.TempDir(), Profile: "web", Version: instance.Pin}
	p := filepath.Join(c.Data, "sentinel")
	if err := os.WriteFile(p, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Install(t.Context(), c); err == nil || !strings.Contains(err.Error(), "非空") {
		t.Fatalf("不应接管既有数据：%v", err)
	}
	if _, err := os.Stat(c.Root); !os.IsNotExist(err) {
		t.Fatal("预检不得创建管理器目录")
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "keep" {
		t.Fatal("修改了旧数据")
	}
}
