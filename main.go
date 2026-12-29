package main

import (
	"fmt"
	"os"

	laravel "go.laravel.com"
	"madong/bootstrap"
)

func main() {
	bootstrap.InstallConsoleFilter()
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "serve" {
		serveArgs := args
		if len(args) > 0 {
			serveArgs = args[1:]
		}
		if err := bootstrap.Serve(serveArgs); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	laravel.Run(bootstrap.Options())
}
