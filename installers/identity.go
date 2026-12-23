//go:build ignore

// Only installers/build.sh runs this helper. It stops the build of a distribution whose names the program would refuse
// as it starts.
package main

import (
	"fmt"
	"os"

	"github.com/matapao/ytre/internal/identity"
)

func main() {
	file := os.Args[1]
	b, err := os.ReadFile(file)
	if err == nil {
		_, err = identity.Parse(b)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", file, err)
		os.Exit(1)
	}
}
