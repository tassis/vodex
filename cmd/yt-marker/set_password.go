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
	password, err := read("請輸入工作台的新密碼（帳號 admin）：")
	if err != nil {
		return nil, err
	}
	confirm, err := read("請再次輸入密碼：")
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(password, confirm) {
		return nil, errors.New("兩次輸入的密碼不一致，未更新密碼")
	}
	return password, nil
}

func (o *options) passwordCommand() *cobra.Command {
	return &cobra.Command{
		Use: "set-password", Short: "設定或重設工作台 admin 密碼",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("請在提示後輸入密碼，或從標準輸入提供密碼")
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
			cmd.Println("已設定工作台帳號 admin 的密碼。若服務正在執行，請重新啟動以套用。")
			return nil
		},
	}
}
