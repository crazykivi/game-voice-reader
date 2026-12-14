//go:build windows && amd64 && cgo

package main

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/crazykivi/game-voice-reader/internal/app"
	"github.com/crazykivi/game-voice-reader/internal/ui"
)

func main() {
	application, err := app.NewPortableApplication()
	if err != nil {
		showStartupError(err)
		return
	}
	defer application.Close()
	if err := ui.Run(application); err != nil {
		showStartupError(err)
	}
}

func showStartupError(err error) {
	message, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Не удалось запустить Game Voice Reader:\n\n%v", err))
	title, _ := syscall.UTF16PtrFromString("Game Voice Reader")
	user32 := syscall.NewLazyDLL("user32.dll")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
}
