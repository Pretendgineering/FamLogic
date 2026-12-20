// Command guard is the real-data guard. It exits 1 when it finds anything
// outside the synthetic vocabulary.
//
//	go run ./cmd/guard -root ../..
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/pretendgineering/famlogic/tools/fixtures/internal/guard"
)

func main() {
	root := flag.String("root", ".", "repository root to scan")
	vocab := flag.String("vocab", "vocabulary.json", "synthetic vocabulary file")
	flag.Parse()
	v, err := guard.LoadVocabulary(*vocab)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	findings, err := guard.Scan(*root, *vocab, v)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "real-data guard: %d finding(s)\n", len(findings))
		os.Exit(1)
	}
	fmt.Println("real-data guard passed")
}
