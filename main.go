package main

import (
	"os"

	"github.com/nesterd/nester/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
