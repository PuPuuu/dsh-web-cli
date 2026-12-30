package dsh

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// DefaultProfile 只放行已知内置配置，不猜测自定义插件、YAML 表达式或 patch 的语义。
func DefaultProfile(c instance.Config) error {
	manifest := filepath.Join(c.ProfilePath(), "package.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	var p struct {
		Name         string                     `json:"name"`
		Private      bool                       `json:"private"`
		Dependencies map[string]json.RawMessage `json:"dependencies"`
		DSH          struct {
			Profile struct {
				Bundles []string `json:"bundles"`
			} `json:"profile"`
		} `json:"dsh"`
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	bundles := []string{"@deepseek-ai/dsh-base", "@deepseek-ai/dsh-web-app"}
	if c.Profile == "desktop" {
		bundles = append(bundles, "@deepseek-ai/dsh-desktop-host")
	}
	if !json.Valid(data) || dec.Decode(&p) != nil || p.Dependencies == nil || len(p.Dependencies) != 0 || !slices.Equal(p.DSH.Profile.Bundles, bundles) {
		return errors.New("仅允许官方基础 bundles，检测到自定义 profile 或插件，未自动处理")
	}
	for _, dir := range []string{c.ProfilePath(), c.Data} {
		for _, name := range []string{"cordis.yml", "cordis.patch.yml", "cordis.yaml", "cordis.patch.yaml"} {
			f, err := os.ReadFile(filepath.Join(dir, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			seen := false
			for line := range strings.SplitSeq(string(f), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if seen || line != "[]" {
					return fmt.Errorf("发现非默认 %s，需人工审查后再迁移", name)
				}
				seen = true
			}
		}
	}
	return nil
}
