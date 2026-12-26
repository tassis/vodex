package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"vodex/internal/auth"
)

func (o *options) apiKeyCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "api-key", Short: "Manage the shared task API bearer key"}
	cmd.AddCommand(&cobra.Command{
		Use: "generate", Short: "Replace the task API key and print the new key once", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token, err := auth.GenerateTaskKey(o.dir)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), token)
			return err
		},
	}, &cobra.Command{
		Use: "revoke", Short: "Revoke the current task API key immediately", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return auth.RevokeTaskKey(o.dir) },
	})
	return cmd
}
