// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MinimaxFlora/setup-wizard/internal/features"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
	"github.com/MinimaxFlora/setup-wizard/internal/tui"
)

func main() {
	sys := system.New()
	svc := features.New(sys)
	ctx := context.Background()
	var opts tui.Options
	var render bool
	var width, height int

	root := &cobra.Command{
		Use:   "zerowrt",
		Short: "ZeroWrt 设置向导",
		RunE: func(cmd *cobra.Command, args []string) error {
			app := tui.New(sys, svc, opts)
			if render {
				fmt.Println(app.Snapshot(width, height))
				return nil
			}
			if !isTTY() {
				// Scripts and serial consoles without a TTY get the
				// status snapshot and the subcommand list instead of a
				// broken full-screen frame.
				st := sys.CollectStatus(ctx)
				fmt.Printf("firmware: %s\nlan: %s\nwan: %s\narch: %s (%s)\nwizard: %s\n",
					st.Firmware, st.LANNet, st.WANProto, st.Arch, st.ArchTag, st.Version)
				fmt.Println("非交互终端：请用 zerowrt status / keep / arch，或在 SSH 终端中运行 zerowrt")
				return nil
			}
			return app.Run()
		},
	}
	root.Flags().StringVar(&opts.SkinID, "skin", "", "皮肤: jade|aurora|ember|graphite")
	root.Flags().StringVar(&opts.Theme, "theme", "", "明暗: dark|light（默认跟随终端）")
	root.Flags().StringVar(&opts.Icons, "icons", "", "图标: symbols|ascii")
	root.Flags().BoolVar(&render, "render", false, "渲染一帧后退出（布局检查）")
	root.Flags().IntVar(&width, "width", 100, "渲染宽度")
	root.Flags().IntVar(&height, "height", 36, "渲染高度")

	root.AddCommand(
		&cobra.Command{
			Use: "version", Short: "显示向导版本",
			Run: func(cmd *cobra.Command, args []string) {
				fmt.Println("setup-wizard " + system.Version)
			},
		},
		&cobra.Command{
			Use: "arch", Short: "显示插件架构标识",
			RunE: func(cmd *cobra.Command, args []string) error {
				tag, err := system.ArchTag(sys.ArchRaw(ctx))
				if err != nil {
					return err
				}
				fmt.Println(tag)
				return nil
			},
		},
		&cobra.Command{
			Use: "status", Short: "显示系统状态",
			Run: func(cmd *cobra.Command, args []string) {
				st := sys.CollectStatus(ctx)
				fmt.Printf("firmware: %s\nlan: %s\nwan: %s\narch: %s (%s)\nwizard: %s\n",
					st.Firmware, st.LANNet, st.WANProto, st.Arch, st.ArchTag, st.Version)
			},
		},
		&cobra.Command{
			Use: "keep", Short: "确认保留新网络配置（取消 120 秒回滚）",
			RunE: func(cmd *cobra.Command, args []string) error {
				out, err := svc.KeepNetwork()
				fmt.Println(out)
				return err
			},
		},
		&cobra.Command{
			// Detached by armRollback via setsid; not a user command.
			Use: "rollback-watch <generation>", Hidden: true, Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return svc.RollbackWatch(args[0])
			},
		},
	)
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func isTTY() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}
