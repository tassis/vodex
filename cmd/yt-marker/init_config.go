package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"yt-marker/internal/config"
)

func (o *options) initCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init-config",
		Short: "Create a configuration file without replacing an existing one",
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
		fmt.Fprintf(cmd.OutOrStdout(), "Created %s. Start the server to finish setup in your browser.\n", path)
	} else if reportExisting {
		fmt.Fprintf(cmd.OutOrStdout(), "Kept existing configuration at %s\n", path)
	}
	return nil
}
