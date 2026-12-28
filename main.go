package main

import (
	laravel "go.laravel.com"
	"madong/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
