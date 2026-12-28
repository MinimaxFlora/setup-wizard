// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MinimaxFlora/setup-wizard/internal/features"
	"github.com/MinimaxFlora/setup-wizard/internal/i18n"
	"github.com/MinimaxFlora/setup-wizard/internal/system"
	"github.com/MinimaxFlora/setup-wizard/internal/tui"
)

func main() {
	sys := system.New()
	svc := features.New(sys)
	ctx := context.Background()
	// CLI help follows the same language priority as the TUI:
	// saved choice, then LuCI's language, then the POSIX locale.
	saved := sys.LoadSettings(ctx)
	tr := i18n.New(i18n.Detect(saved.Language,
		sys.UCIGet(ctx, "luci.main.lang"),
		firstEnv("LC_ALL", "LC_MESSAGES", "LANG")))
	sys.Tr, svc.Tr = tr, tr
	var opts tui.Options
	var render bool
	var width, height int

	root := &cobra.Command{
		Use:   "zerowrt",
		Short: tr.T("cli.short"),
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
				fmt.Println(tr.T("cli.non_tty"))
				return nil
			}
			return app.Run()
		},
	}
	root.Flags().StringVar(&opts.Lang, "lang", "", tr.T("cli.flag_lang"))
	root.Flags().StringVar(&opts.SkinID, "skin", "", tr.T("cli.flag_skin"))
	root.Flags().StringVar(&opts.Theme, "theme", "", tr.T("cli.flag_theme"))
	root.Flags().StringVar(&opts.Icons, "icons", "", tr.T("cli.flag_icons"))
	root.Flags().BoolVar(&render, "render", false, tr.T("cli.flag_render"))
	root.Flags().IntVar(&width, "width", 100, tr.T("cli.flag_width"))
	root.Flags().IntVar(&height, "height", 36, tr.T("cli.flag_height"))

	root.AddCommand(
		&cobra.Command{
			Use: "version", Short: tr.T("cli.version"),
			Run: func(cmd *cobra.Command, args []string) {
				fmt.Println("setup-wizard " + system.Version)
			},
		},
		&cobra.Command{
			Use: "arch", Short: tr.T("cli.arch"),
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
			Use: "status", Short: tr.T("cli.status"),
			Run: func(cmd *cobra.Command, args []string) {
				st := sys.CollectStatus(ctx)
				fmt.Printf("firmware: %s\nlan: %s\nwan: %s\narch: %s (%s)\nwizard: %s\n",
					st.Firmware, st.LANNet, st.WANProto, st.Arch, st.ArchTag, st.Version)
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

// firstEnv returns the first non-empty environment variable.
func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}
