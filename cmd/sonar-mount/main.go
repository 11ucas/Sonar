package main

import (
	"os"

	"github.com/11ucas/sonar/internal/mountcli"
)

func main() {
	os.Exit(mountcli.Main(os.Args[1:]))
}
