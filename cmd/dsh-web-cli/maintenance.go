package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/manager"
)

func maintain(ctx context.Context, op string, args []string) error {
	t := manager.Transfer{Operation: op}
	f := flag.NewFlagSet(op, flag.ContinueOnError)
	f.SetOutput(io.Discard)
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
	if err := f.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Println(usage)
		return nil
	} else if err != nil || f.NArg() != 0 || op != "verify" && dry == t.Apply {
		return fmt.Errorf("%w：%s 需要选择 --dry-run 或 --apply；verify 仅接受 --from", errUsage, op)
	}
	if reuse {
		return t.Adopt(ctx, os.Stdout)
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
				fmt.Println("已撤回管理归属，不回灌数据；旧实例未自动启动。")
			} else {
				fmt.Println("可撤回管理归属，未更改。")
			}
			return nil
		}
		if err := manager.Recover(ctx, c, t.Apply); err != nil {
			return err
		}
		if t.Apply {
			fmt.Println("旧记录已隔离，未启动实例。")
		} else {
			fmt.Println("旧记录可隔离；未改动。")
		}
		return nil
	}
	return t.Execute(ctx, os.Stdout)
}

func importNode(ctx context.Context, args []string) error {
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
	if f.Parse(args[1:]) != nil || f.NArg() != 0 || *dry == *apply {
		return errUsage
	}
	path, err := dsh.ImportNode(ctx, *source, *dest, *sum, *apply)
	if err != nil {
		return err
	}
	if *apply {
		fmt.Println("私有 Node 已导入；首次安装设置 DSH_WEB_NODE 为：", path)
	} else {
		fmt.Println("校验通过，未写入；计划路径：", path)
	}
	return nil
}
