package dsh

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// OfficialProfiles 只识别内置模板。desktop 仅作为原目录证据，不作为 CLI 的启动 profile。
func OfficialProfiles(c instance.Config) error {
	for _, name := range []string{"profiles", "sessions", "storages"} {
		fi, err := os.Lstat(filepath.Join(c.Data, name))
		if errors.Is(err, os.ErrNotExist) && name != "profiles" {
			continue
		}
		if err != nil || !fi.IsDir() {
			return errors.New("官方数据目录布局无法确认，拒绝使用链接或非目录")
		}
	}
	found := false
	for _, profile := range []string{"desktop", "web"} {
		candidate := c
		candidate.Profile = profile
		fi, err := os.Lstat(candidate.ProfilePath())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !fi.IsDir() {
			return errors.New("官方 profile 必须是普通目录")
		}
		if err := DefaultProfile(candidate); err != nil {
			return err
		}
		found = true
	}
	if !found {
		return errors.New("未识别到官方 desktop 或 web profile，不能推断数据归属")
	}
	return nil
}
