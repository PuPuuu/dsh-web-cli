package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/manager"
)

// 对维护命令要求明确且唯一的模式，拒绝重复参数和 --apply=false 等歧义形式。
func parseMaintenance(f *flag.FlagSet, args []string, needsMode bool) error {
	seen := map[string]bool{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if seen[name] {
			return errUsage
		}
		seen[name] = true
		if (name == "apply" || name == "dry-run" || name == "reuse-home" || name == "confirm-stopped") && arg != "--"+name {
			return errUsage
		}
	}
	if f.Parse(args) != nil || f.NArg() != 0 || needsMode && seen["apply"] == seen["dry-run"] {
		return errUsage
	}
	return nil
}

func (o *output) maintain(ctx context.Context, op string, args []string) error {
	t := manager.Transfer{Operation: op}
	f := flag.NewFlagSet(op, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	if op == "adopt" {
		f.StringVar(&t.From, "from", "", "已确认的 DSH 数据根")
		f.StringVar(&t.Backup, "backup", "", "停写后的独立冷备")
		f.StringVar(&t.Version, "source-version", "", "最后写入数据的 DSH 精确版本")
		confirmed := f.Bool("confirm-stopped", false, "确认其他写入者已退出并禁止自动重拉")
		dry := f.Bool("dry-run", false, "只读预检")
		f.BoolVar(&t.Apply, "apply", false, "安装同版本并绑定，不启动")
		if parseMaintenance(f, args, true) != nil || *dry == t.Apply || !*confirmed || t.From == "" || t.Backup == "" || t.Version == "" {
			return errUsage
		}
		o.data = map[string]any{"dry_run": *dry, "apply_requested": t.Apply, "reuse_home": true}
		if err := t.AdoptOfficial(ctx, o.text); err != nil {
			return err
		}
		if t.Apply {
			fmt.Fprintln(o.text, "已绑定原数据，未启动。确认其他写入者仍已退出，再执行 start。")
		} else {
			fmt.Fprintln(o.text, "冷备与原数据一致，未写入。请独立核实原版本和停写状态。")
		}
		return nil
	}
	if op == "migrate" || op == "restore" || op == "verify" {
		f.StringVar(&t.From, "from", "", "来源绝对路径")
	}
	if op != "recover" && op != "verify" && op != "detach" {
		f.StringVar(&t.Dest, "dest", "", "不存在的输出目录")
	}
	var reuse bool
	if op == "migrate" {
		f.BoolVar(&reuse, "reuse-home", false, "显式复用原外部数据")
		f.StringVar(&t.Backup, "backup", "", "已停写并完成的独立冷副本")
		f.StringVar(&t.Node, "node", "", "原 Node 绝对路径")
		f.StringVar(&t.WorkDir, "work-dir", "", "显式保留原工作目录")
	}
	if op == "upgrade" {
		f.StringVar(&t.Version, "to", "", "精确版本")
		f.StringVar(&t.Backup, "backup", "", "升级前快照目录")
	}
	var dry bool
	if op != "verify" {
		f.BoolVar(&dry, "dry-run", false, "只读预检")
		f.BoolVar(&t.Apply, "apply", false, "确认源已停写，执行操作")
	}
	if parseMaintenance(f, args, op != "verify") != nil || op != "verify" && dry == t.Apply {
		return errUsage
	}
	if f.Lookup("from") != nil && t.From == "" || f.Lookup("dest") != nil && t.Dest == "" {
		return errUsage
	}
	if op == "upgrade" && (t.Version == "" || t.Backup == "") || reuse && (t.Backup == "" || t.Node == "") {
		return errUsage
	}
	o.data = map[string]any{"dry_run": dry, "apply_requested": t.Apply, "reuse_home": reuse}
	if reuse {
		return t.Adopt(ctx, o.text)
	}
	if op == "migrate" && (t.Backup != "" || t.Node != "" || t.WorkDir != "") {
		return errUsage
	}
	if op == "recover" || op == "detach" {
		c, ok, err := instance.Load("")
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("尚未安装 Go 实例")
		}
		if op == "detach" {
			if err := manager.Detach(ctx, c, t.Apply); err != nil {
				return err
			}
			if t.Apply {
				fmt.Fprintln(o.text, "已撤回管理归属，不回灌数据；旧实例未自动启动。")
			} else {
				fmt.Fprintln(o.text, "可撤回管理归属，未更改。")
			}
			return nil
		}
		if err := manager.Recover(ctx, c, t.Apply); err != nil {
			return err
		}
		if t.Apply {
			fmt.Fprintln(o.text, "旧记录已隔离，未启动实例。")
		} else {
			fmt.Fprintln(o.text, "旧记录可隔离；未改动。")
		}
		return nil
	}
	return t.Execute(ctx, o.text)
}

func (o *output) importNode(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "import" {
		return errUsage
	}
	f := flag.NewFlagSet("node import", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	source := f.String("from", "", "本地官方包")
	dest := f.String("dest", "", "目标新目录")
	sum := f.String("sha256", "", "独立核对的摘要")
	dry := f.Bool("dry-run", false, "只读")
	apply := f.Bool("apply", false, "导入")
	if parseMaintenance(f, args[1:], true) != nil || *dry == *apply || *source == "" || *dest == "" || *sum == "" {
		return errUsage
	}
	o.data = map[string]any{"action": "import", "dry_run": *dry, "apply_requested": *apply}
	path, err := dsh.ImportNode(ctx, *source, *dest, *sum, *apply)
	if err != nil {
		return err
	}
	if *apply {
		fmt.Fprintln(o.text, "私有 Node 已导入；首次安装设置 DSH_WEB_NODE 为：", path)
	} else {
		fmt.Fprintln(o.text, "校验通过，未写入；计划路径：", path)
	}
	return nil
}
