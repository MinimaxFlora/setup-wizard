// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MinimaxFlora/setup-wizard/internal/features"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
	"github.com/MinimaxFlora/setup-wizard/internal/ui"
)

func main() {
	sys := system.New()
	svc := features.New(sys)
	ctx := context.Background()

	root := &cobra.Command{
		Use:   "zerowrt",
		Short: "ZeroWrt 设置向导",
		RunE: func(cmd *cobra.Command, args []string) error {
			return (&ui.App{Sys: sys, Svc: svc}).Run()
		},
	}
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
				fmt.Println(tag)
				return err
			},
		},
		&cobra.Command{
			Use: "status", Short: "显示系统状态",
			Run: func(cmd *cobra.Command, args []string) {
				tag, err := system.ArchTag(sys.ArchRaw(ctx))
				if err != nil {
					tag = "unsupported"
				}
				fmt.Printf("firmware: %s\nlan: %s\nwan: %s\narch: %s (%s)\nwizard: %s\n",
					sys.FirmwareVersion(), sys.LANIP(ctx), sys.WANProto(ctx),
					sys.ArchRaw(ctx), tag, system.Version)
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
	)
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
