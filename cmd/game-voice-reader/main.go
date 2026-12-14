//go:build !windows || !amd64 || !cgo

package main

import "fmt"

var version = "dev"

func main() {
	fmt.Printf("Game Voice Reader %s — проект находится в разработке.\n", version)
}
