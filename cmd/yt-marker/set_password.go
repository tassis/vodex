package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"yt-marker/internal/auth"
)

func promptPassword(in io.Reader, out io.Writer) ([]byte, error) {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		// Allow a secret file on stdin, including a single trailing CRLF.
		b, err := io.ReadAll(io.LimitReader(in, auth.MaxPasswordBytes+3))
		return bytes.TrimSuffix(bytes.TrimSuffix(b, []byte("\n")), []byte("\r")), err
	}
	read := func(prompt string) ([]byte, error) {
		fmt.Fprint(out, prompt)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		return b, err
	}
	password, err := read("New password for admin: ")
	if err != nil {
		return nil, err
	}
	confirm, err := read("Confirm password: ")
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(password, confirm) {
		return nil, errors.New("passwords do not match, password unchanged")
	}
	return password, nil
}

func (o *options) passwordCommand() *cobra.Command {
	return &cobra.Command{
		Use: "set-password", Short: "Set or reset the admin password",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("enter a password at the prompt or provide one on standard input")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			password, err := promptPassword(cmd.InOrStdin(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if err = auth.SavePassword(o.dir, password); err != nil {
				return err
			}
			cmd.Println("Admin password saved. Restart any running server to apply it.")
			return nil
		},
	}
}
