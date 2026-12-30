package service

import (
	"cmp"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// 服务名只取决于实例根，不能通过更换端口、版本或程序创建第二个启动项。
func unitPath(c instance.Config, platform string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(c.Root))
	name := fmt.Sprintf("io.shkey.dsh-web-cli.go.%x", sum[:16])
	switch platform {
	case "darwin":
		return filepath.Join(home, "Library/LaunchAgents", name+".plist"), nil
	case "linux":
		dir := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
		return filepath.Join(dir, "systemd/user", name+".service"), nil
	default:
		return "", fmt.Errorf("%s 不支持用户级服务", platform)
	}
}

func validPath(s string) bool {
	return filepath.IsAbs(s) && filepath.Clean(s) == s && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

func (r registration) render() (string, error) {
	if !validPath(r.Binary) || !validPath(r.Config.Node) || strings.Contains(filepath.Dir(r.Config.Node), ":") {
		return "", errors.New("服务需要有效的程序和 Node 绝对路径，Node 目录不能含冒号")
	}
	path := filepath.Dir(r.Config.Node) + ":/usr/bin:/bin:/usr/sbin:/sbin"
	if r.Platform == "darwin" {
		return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array><string>%s</string><string>run</string><string>--managed</string></array>
  <key>EnvironmentVariables</key><dict>
    <key>DSH_WEB_HOME</key><string>%s</string>
    <key>PATH</key><string>%s</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>ExitTimeOut</key><integer>60</integer>
</dict></plist>
`, strings.TrimSuffix(filepath.Base(r.Unit), ".plist"), xmlText(r.Binary), xmlText(r.Config.Root), xmlText(path)), nil
	}
	// systemd 对可执行文件名另有安全检查，即使加引号也不能表示这些字符。
	if strings.ContainsAny(r.Binary, `"'\*?[]`) {
		return "", errors.New("systemd 不支持程序路径中的引号、反斜杠或通配符")
	}
	// Environment 不展开 $；程序路径含 $ 时用 : 禁止变量替换。两者均展开 %。
	binary := r.Binary
	if strings.Contains(binary, "$") {
		binary = ":" + binary
	}
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace
	return fmt.Sprintf(`[Unit]
Description=DSH Web CLI

[Service]
Type=exec
Environment="DSH_WEB_HOME=%s"
Environment="PATH=%s"
ExecStart="%s" run --managed
KillMode=mixed
SendSIGKILL=no

[Install]
WantedBy=default.target
`, quote(r.Config.Root), quote(path), quote(binary)), nil
}

func xmlText(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s)) // strings.Builder 不会返回写入错误。
	return b.String()
}
