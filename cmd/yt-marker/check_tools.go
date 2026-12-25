package main

import (
	"errors"

	"github.com/spf13/cobra"

	"yt-marker/internal/media"
)

func checkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check-tools",
		Short: "Check paths and versions for FFmpeg, Node.js and yt-dlp",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !media.Print(cmd.OutOrStdout(), media.Inspect(cmd.Context())) {
				return errors.New("one or more media tools are unavailable")
			}
			return nil
		},
	}
}
