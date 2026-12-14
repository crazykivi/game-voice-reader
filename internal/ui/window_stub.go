//go:build !windows || !amd64 || !cgo

package ui

import (
	"errors"

	"github.com/crazykivi/game-voice-reader/internal/app"
)

func Run(*app.Application) error {
	return errors.New("native Windows UI is unavailable on this platform")
}
