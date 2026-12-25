package main

import (
	"errors"

	"github.com/spf13/cobra"

	"yt-marker/internal/media"
)

func checkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check-tools",
		Short: "檢查 FFmpeg、Node.js 和 yt-dlp 的路徑與版本",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !media.Print(cmd.OutOrStdout(), media.Inspect(cmd.Context())) {
				return errors.New("部分媒體工具無法使用")
			}
			return nil
		},
	}
}
