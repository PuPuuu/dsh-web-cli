package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 不转发原始 stdout/stderr：例如 launchctl print 可能包含完整环境变量。
func command(ctx context.Context, tool string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, tool, args...).Run(); err != nil {
		return fmt.Errorf("%s %q：%w", tool, args, errors.Join(err, ctx.Err()))
	}
	return nil
}

func (r registration) native(ctx context.Context, op string) error {
	name := filepath.Base(r.Unit)
	switch r.Platform {
	case "darwin":
		domain := "gui/" + strconv.Itoa(os.Getuid())
		target := domain + "/" + strings.TrimSuffix(name, ".plist")
		switch op {
		case "install":
			if err := command(ctx, "launchctl", "bootstrap", domain, r.Unit); err != nil {
				return err
			}
			return command(ctx, "launchctl", "kickstart", target)
		case "status":
			return command(ctx, "launchctl", "print", target)
		case "remove":
			// bootstrap 可能未完成。仅在原生查询明确表示该服务不存在时允许撤销残留文件。
			if err := command(ctx, "launchctl", "print", target); err != nil {
				var exit *exec.ExitError
				if ctx.Err() == nil && errors.As(err, &exit) && exit.ExitCode() == 113 {
					return nil
				}
				return err
			}
			return command(ctx, "launchctl", "bootout", domain, r.Unit)
		}
	case "linux":
		switch op {
		case "install":
			if err := command(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
				return err
			}
			return command(ctx, "systemctl", "--user", "enable", "--now", name)
		case "status":
			if err := command(ctx, "systemctl", "--user", "is-enabled", "--quiet", name); err != nil {
				return err
			}
			return command(ctx, "systemctl", "--user", "is-active", "--quiet", name)
		case "remove":
			return command(ctx, "systemctl", "--user", "disable", "--now", name)
		}
	}
	return errors.New("不支持的用户服务平台或操作")
}
