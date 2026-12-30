package legacy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

var historicalPID = regexp.MustCompile(`^legacy-home-migration-[0-9]{8}-[0-9]{4}\.launcher\.pid$`)

// 只忽略已退出的一次性搬迁工具记录。未知 PID、活动 PID 及 run 下的任何记录仍阻断。
func retiredLauncher(path string) bool {
	b, err := readFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 31)
	if err != nil || pid < 2 {
		return false
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return false
	}
	defer p.Release()
	err = p.Signal(syscall.Signal(0))
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

// 不凭 PID 或记录内容断言进程已退出。包括损坏记录和断链在内，均保留现场。
func checkState(c instance.Config) error {
	for _, dir := range []string{c.Root, c.Data} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			if dir == c.Root && historicalPID.MatchString(name) && retiredLauncher(filepath.Join(dir, name)) {
				continue
			}
			if strings.HasPrefix(name, ".dsh-web-cli") || strings.HasPrefix(name, "runtime.candidate.") ||
				name == "instance.json" || name == "service.json" || name == "operation.json" ||
				name == ".installing" || name == ".migrating" ||
				name == ".active" || name == ".lock" || strings.HasSuffix(name, ".lease") || strings.HasSuffix(name, ".pid") {
				return fmt.Errorf("存在其他管理记录或租约，不能确认已停止：%s", filepath.Join(dir, name))
			}
		}
	}
	entries, err := optionalDir(filepath.Join(c.Root, "run"))
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("旧 run 目录仍有进程记录或未知状态（%s），请先核实所有写入者已停止", entries[0].Name())
	}
	return nil
}

func optionalDir(path string) ([]os.DirEntry, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if err := checkPath(path, true); err != nil {
		return nil, err
	}
	return os.ReadDir(path)
}

// lib/platform.sh 的两个 label 都能自定义，不能只找默认文件名。此处只检查
// 用户级落盘单元；不调用 launchctl/systemctl，也不能据此证明没有其他写入者。
func checkUnits(home string, c instance.Config) error {
	for _, subdir := range []string{"Library/LaunchAgents", ".config/systemd/user"} {
		dir := filepath.Join(home, subdir)
		entries, err := optionalDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			ext := filepath.Ext(e.Name())
			if ext != ".plist" && ext != ".service" && ext != ".timer" {
				continue
			}
			path := filepath.Join(dir, e.Name())
			label := strings.TrimSuffix(e.Name(), ext)
			if label == "io.shkey.dsh-web-cli" || label == "io.shkey.dsh-web-cli-update" ||
				label != "" && (label == os.Getenv("DSH_WEB_LABEL") || label == os.Getenv("DSH_WEB_UPDATE_LABEL")) {
				return fmt.Errorf("仍有可能重启或升级旧实例的启动单元：%s", path)
			}
			raw, err := readFile(path)
			if err != nil {
				return fmt.Errorf("无法核验用户启动单元：%w", err)
			}
			text := string(raw)
			for _, marker := range []string{c.Root, c.Data, "DSH_WEB_", "dsh-web-cli", "Daily stable DSH update check"} {
				if strings.Contains(text, marker) {
					return fmt.Errorf("仍有可能重启或升级旧实例的启动单元：%s", path)
				}
			}
		}
	}
	return nil
}
