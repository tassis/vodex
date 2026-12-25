package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"yt-marker/internal/config"
)

func (o *options) initCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init-config",
		Short: "建立設定檔，保留既有內容",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return initFile(cmd, o.configPath(), true)
		},
	}
}

func initFile(cmd *cobra.Command, path string, reportExisting bool) error {
	created, err := config.Init(path)
	if err != nil {
		return err
	}
	if created {
		fmt.Fprintf(cmd.OutOrStdout(), "已建立 %s，啟動後可在瀏覽器完成首次設定\n", path)
	} else if reportExisting {
		fmt.Fprintf(cmd.OutOrStdout(), "已保留既有設定檔 %s\n", path)
	}
	return nil
}
