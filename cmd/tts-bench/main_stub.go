//go:build !windows || !amd64 || !cgo

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "tts-bench требует Windows x64 и включённый CGO.")
	os.Exit(1)
}
