//go:build !windows || !amd64 || !cgo

package app

import "errors"

var ErrNativeRuntimeUnavailable = errors.New("Game Voice Reader runtime requires Windows x64 with CGO enabled")

type Application struct{}

func NewPortableApplication() (*Application, error) {
	return nil, ErrNativeRuntimeUnavailable
}

func (a *Application) Close() {}
