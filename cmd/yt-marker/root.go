package main

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newRoot(args []string) *cobra.Command {
	root := &cobra.Command{
		Use:           "yt-marker",
		Short:         "YouTube 直播追錄、逐字稿與事件分析工作台",
		Long:          "YouTube 直播追錄、逐字稿與事件分析工作台。省略指令時執行 serve。",
		Example:       "  yt-marker init-config\n  yt-marker set-password\n  yt-marker check-tools\n  yt-marker serve --listen 0.0.0.0 --port 8787",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	var o options
	root.PersistentFlags().StringVar(&o.dir, "data", "", "資料目錄（預設使用 YT_DATA 或執行檔旁的 data）")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if o.dir == "" {
			o.dir = os.Getenv("YT_DATA")
		}
		if o.dir == "" {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			o.dir = filepath.Join(filepath.Dir(exe), "data")
		}
		return nil
	}

	serve, initConfig := o.serveCommand(), o.initCommand()
	for _, c := range []*cobra.Command{serve, initConfig} {
		c.Flags().StringVar(&o.config, "config", "", "JSON 設定檔（預設為資料目錄內的 config.json）")
	}
	root.AddCommand(serve, initConfig, o.passwordCommand(), checkCommand())
	root.SetArgs(commandArgs(args))
	return root
}

type options struct{ dir, config string }

func (o *options) configPath() string {
	if o.config != "" {
		return o.config
	}
	return filepath.Join(o.dir, "config.json")
}
