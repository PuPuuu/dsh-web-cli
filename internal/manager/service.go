package manager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/service"
)

func manual(c instance.Config) error {
	if _, err := os.Lstat(filepath.Join(c.Root, "service.json")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("存在系统托管记录，请使用 service status 或 service remove，不与手动操作混用")
	}
	return nil
}

// 服务登记与手动启动、备份互斥；系统管理器拉起的 run --managed 使用实例运行锁。
func Service(ctx context.Context, c instance.Config, op string, apply bool, w io.Writer) (result error) {
	if op == "status" {
		return service.Manage(ctx, c, op, false, w)
	}
	if err := c.CheckLayout(); err != nil {
		return err
	}
	lock, err := exclusive(c.Owner())
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, lock.Close()) }()
	if op == "install" {
		if c.Schema == instance.OfficialAdoption {
			return errors.New("复用已有官方数据时不允许登录自启，请先确认其他写入者已退出")
		}
		if err := stopped(c); err != nil {
			return err
		}
		if _, err := CheckStart(ctx, c); err != nil {
			return err
		}
		if err := dsh.DataCheck(c); err != nil {
			return err
		}
	}
	if err := service.Manage(ctx, c, op, apply, w); err != nil {
		return err
	}
	if !apply {
		return nil
	}
	wait, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		st, err := Inspect(wait, c)
		if err == nil {
			if op == "remove" && st.State == "stopped" {
				return checkPort(c)
			}
			if op == "install" && (st.State == "web_ready" || st.State == "degraded" && st.Reason == "auth_unavailable") {
				steady, e := WaitStable(wait, c, 15*time.Second)
				if e != nil || steady.State != "web_ready" {
					return errors.Join(fmt.Errorf("托管实例未稳定就绪：%s %s", steady.State, steady.Reason), e)
				}
				fmt.Fprintln(w, "托管实例的 Web 入口已就绪，工作区与会话未验证。")
				return nil
			}
			if st.State == "degraded" {
				return fmt.Errorf("托管状态异常：%s", st.Reason)
			}
		}
		select {
		case <-wait.Done():
			return errors.Join(errors.New("系统操作已请求，实例状态未确认；请核实 service status 与 status"), wait.Err(), err)
		case <-tick.C:
		}
	}
}
