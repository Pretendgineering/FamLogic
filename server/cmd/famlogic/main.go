// Command famlogic is the FamLogic server. Right now it reads its
// configuration, prepares the data directory and exits; the HTTP server
// arrives with S01 task 4.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/pretendgineering/famlogic/server/internal/config"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/version"
)

func run(out, errOut io.Writer, args []string, getenv func(string) string) int {
	for _, a := range args {
		if a == "--version" {
			fmt.Fprintln(out, version.String())
			return 0
		}
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		fmt.Fprintf(errOut, "FamLogic cannot start:\n%s\n", err)
		return 2
	}
	layout, err := datadir.Prepare(cfg.DataDir)
	if err != nil {
		fmt.Fprintf(errOut, "FamLogic cannot start: %s\n", err)
		return 1
	}
	fmt.Fprintf(out, "%s\ndata directory %s\nport %d\n", version.String(), layout.Root, cfg.Port)
	return 0
}

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:], os.Getenv))
}
