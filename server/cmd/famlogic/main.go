// Command famlogic is the FamLogic server. In this skeleton it only prints
// its version and exits; the HTTP server arrives with S01.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/pretendgineering/famlogic/server/internal/version"
)

func run(out io.Writer) int {
	fmt.Fprintln(out, version.String())
	return 0
}

func main() {
	os.Exit(run(os.Stdout))
}
