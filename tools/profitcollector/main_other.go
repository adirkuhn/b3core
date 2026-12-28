//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "profitcollector runs on Windows, next to Profit")
	os.Exit(1)
}
