package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"vodex/internal/config"
	"vodex/internal/media"
)

func (o *options) checkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check-tools",
		Short: "Check paths and versions for FFmpeg, Node.js and yt-dlp",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var cfg config.Config
			var err error
			if o.config == "" {
				cfg, err = config.Load(o.dir)
			} else {
				cfg, err = config.Read(o.config)
			}
			if err != nil {
				return err
			}
			tools := media.NewTools(o.dir, cfg.Settings)
			if !media.Print(cmd.OutOrStdout(), tools.Inspect(cmd.Context())) {
				return errors.New("one or more media tools are unavailable")
			}
			return nil
		},
	}
}

func (o *options) updateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "update-yt-dlp",
		Short: "Install or update the managed yt-dlp stable release",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			result, err := media.UpdateDownloader(ctx, o.dir)
			if err != nil {
				return err
			}
			action := "Already up to date"
			if result.Changed {
				action = "Installed"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: yt-dlp %s\n", action, result.Version)
			return nil
		},
	}
}
