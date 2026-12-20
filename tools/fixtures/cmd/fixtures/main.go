// Command fixtures writes the synthetic Cedar and Lake fixtures.
//
//	go run ./cmd/fixtures -seed 1 -out ../../contracts/fixtures/groups.json
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/pretendgineering/famlogic/tools/fixtures/internal/gen"
)

func main() {
	seed := flag.Uint64("seed", 1, "seed; the same seed gives byte-identical output")
	out := flag.String("out", "", "output file (default: standard output)")
	flag.Parse()
	b, err := gen.JSON(gen.Generate(*seed))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out == "" {
		os.Stdout.Write(b)
		return
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
