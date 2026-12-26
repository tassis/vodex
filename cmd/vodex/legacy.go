package main

import "strings"

// Existing systemd units and scripts use Go flag syntax, with no subcommand.
// Only translate that invocation style. Explicit commands go straight to Cobra.
func commandArgs(args []string) []string {
	if len(args) == 0 {
		return []string{"serve"}
	}
	if !strings.HasPrefix(args[0], "-") {
		return args
	}
	switch args[0] {
	case "-h", "--help", "-v", "--version":
		return args
	}
	cmd := "serve"
	var flags []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		key, _, assigned := strings.Cut(arg, "=")
		switch key {
		case "-init-config", "--init-config", "-set-password", "--set-password", "-check-tools", "--check-tools":
			if cmd != "serve" || assigned {
				return args
			}
			cmd = strings.TrimLeft(arg, "-")
		case "-data", "--data", "-port", "--port", "-config", "--config", "-listen", "--listen":
			flags = append(flags, "--"+strings.TrimLeft(arg, "-"))
			if !assigned && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		case "-help":
			return []string{"--help"}
		default:
			if !strings.HasPrefix(arg, "-") {
				return args
			}
			flags = append(flags, arg)
		}
	}
	return append([]string{cmd}, flags...)
}
