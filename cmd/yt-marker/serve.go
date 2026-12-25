package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"yt-marker/internal/config"
	"yt-marker/internal/server"
)

func (o *options) serveCommand() *cobra.Command {
	var listen string
	var port int
	serve := &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP server and job queue",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := o.configPath()
			if o.config == "" {
				if err := initFile(cmd, path, false); err != nil {
					return err
				}
			}
			cfg, err := config.ReadForServer(path, listen)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return server.Serve(ctx, o.dir, path, cfg, port)
		},
	}
	serve.Flags().StringVar(&listen, "listen", "", "Listen IP address (overrides the configured address)")
	serve.Flags().IntVar(&port, "port", 8787, "HTTP port")
	return serve
}
