package main

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newRoot(args []string) *cobra.Command {
	root := &cobra.Command{
		Use:           "yt-marker",
		Short:         "Record YouTube streams and analyze transcripts",
		Long:          "Record YouTube streams and analyze transcripts. Runs serve by default.",
		Example:       "  yt-marker init-config\n  yt-marker set-password\n  yt-marker check-tools\n  yt-marker serve --listen 0.0.0.0 --port 8787",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	var o options
	root.PersistentFlags().StringVar(&o.dir, "data", "", "Data directory (defaults to YT_DATA or data next to the executable)")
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
		c.Flags().StringVar(&o.config, "config", "", "JSON configuration file (defaults to config.json in the data directory)")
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
