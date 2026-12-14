//go:build !windows

package capture

import "image"

type systemBackend struct{}

func newSystemBackend() backend {
	return systemBackend{}
}

func (systemBackend) Displays() ([]Display, error) {
	return nil, ErrUnsupportedPlatform
}

func (systemBackend) Capture(image.Rectangle) (*image.RGBA, error) {
	return nil, ErrUnsupportedPlatform
}
