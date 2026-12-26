package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRoot(os.Args[1:]).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
