//go:build windows

package capture

import (
	"fmt"
	"image"

	"github.com/kbinani/screenshot"
)

type systemBackend struct{}

func newSystemBackend() backend {
	return systemBackend{}
}

func (systemBackend) Displays() ([]Display, error) {
	count := screenshot.NumActiveDisplays()
	if count <= 0 {
		return nil, ErrNoDisplays
	}

	displays := make([]Display, 0, count)
	for i := 0; i < count; i++ {
		bounds := screenshot.GetDisplayBounds(i)
		if bounds.Empty() {
			return nil, fmt.Errorf("display %d has invalid bounds", i)
		}
		displays = append(displays, Display{Index: i, Bounds: bounds})
	}
	return displays, nil
}

func (systemBackend) Capture(region image.Rectangle) (*image.RGBA, error) {
	return screenshot.CaptureRect(region)
}
