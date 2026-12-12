package main

import (
	"agentforge/internal/cli"
	"fmt"
	"os"
)

func main() {
	if e := cli.Run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
