package main

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newRoot(args []string) *cobra.Command {
	root := &cobra.Command{
		Use:           "vodex",
		Version:       "0.1.0",
		Short:         "AI-powered livestream transcription, indexing, and analysis for personal use",
		Long:          "AI-powered livestream transcription, indexing, and analysis for personal use. Runs serve by default.",
		Example:       "  vodex init-config\n  vodex set-password\n  vodex check-tools\n  vodex serve --listen 0.0.0.0 --port 8787",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	var o options
	root.PersistentFlags().StringVar(&o.dir, "data", "", "Data directory (defaults to VODEX_DATA or data next to the executable)")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if o.dir == "" {
			o.dir = os.Getenv("VODEX_DATA")
		}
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

	serve, initConfig, check := o.serveCommand(), o.initCommand(), o.checkCommand()
	for _, c := range []*cobra.Command{serve, initConfig, check} {
		c.Flags().StringVar(&o.config, "config", "", "JSON configuration file (defaults to config.json in the data directory)")
	}
	root.AddCommand(serve, initConfig, o.passwordCommand(), o.apiKeyCommand(), check, o.updateCommand())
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
