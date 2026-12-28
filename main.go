package main

import (
	laravel "go.laravel.com"
	"madong/bootstrap"
)

func main() {
	bootstrap.InstallConsoleFilter()
	laravel.Run(bootstrap.Options())
}
