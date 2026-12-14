//go:build !windows || !amd64 || !cgo

package main

import "fmt"

func main() {
	fmt.Println("Game Voice Reader requires Windows x64 with CGO enabled.")
}
