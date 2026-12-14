package capture

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"
)

const MaxPixels = 16_777_216

var (
	ErrUnsupportedPlatform  = errors.New("screen capture is not supported on this platform")
	ErrNoDisplays           = errors.New("no active displays found")
	ErrInvalidRegion        = errors.New("capture region is invalid")
	ErrRegionOutsideDisplay = errors.New("capture region must fit inside one display")
	ErrInvalidInterval      = errors.New("capture interval must be greater than zero")
	ErrNilCallback           = errors.New("capture callback is nil")
)

type Display struct {
	Index  int
	Bounds image.Rectangle
}

type Frame struct {
	Image      *image.RGBA
	CapturedAt time.Time
}

type backend interface {
	Displays() ([]Display, error)
	Capture(image.Rectangle) (*image.RGBA, error)
}

type Service struct {
	backend backend
}

func New() *Service {
	return &Service{backend: newSystemBackend()}
}

func (s *Service) Displays() ([]Display, error) {
	if s == nil || s.backend == nil {
		return nil, ErrUnsupportedPlatform
	}

	displays, err := s.backend.Displays()
	if err != nil {
		return nil, fmt.Errorf("list displays: %w", err)
	}
	if len(displays) == 0 {
		return nil, ErrNoDisplays
	}

	result := make([]Display, len(displays))
	copy(result, displays)
	return result, nil
}

func (s *Service) Capture(ctx context.Context, region image.Rectangle) (Frame, error) {
	if ctx == nil {
		return Frame{}, errors.New("capture context is nil")
	}
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	if s == nil || s.backend == nil {
		return Frame{}, ErrUnsupportedPlatform
	}
	if region.Empty() {
		return Frame{}, ErrInvalidRegion
	}

	displays, err := s.Displays()
	if err != nil {
		return Frame{}, err
	}
	if !fitsDisplay(region, displays) {
		return Frame{}, ErrRegionOutsideDisplay
	}
	if int64(region.Dx())*int64(region.Dy()) > MaxPixels {
		return Frame{}, fmt.Errorf("%w: image exceeds %d pixels", ErrInvalidRegion, MaxPixels)
	}

	img, err := s.backend.Capture(region)
	if err != nil {
		return Frame{}, fmt.Errorf("capture region %v: %w", region, err)
	}
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	if img == nil || img.Bounds().Dx() != region.Dx() || img.Bounds().Dy() != region.Dy() {
		return Frame{}, errors.New("capture backend returned an image with unexpected dimensions")
	}

	return Frame{Image: img, CapturedAt: time.Now()}, nil
}

func (s *Service) Run(ctx context.Context, region image.Rectangle, interval time.Duration, onFrame func(Frame) error) error {
	if ctx == nil {
		return errors.New("capture context is nil")
	}
	if interval <= 0 {
		return ErrInvalidInterval
	}
	if onFrame == nil {
		return ErrNilCallback
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		frame, err := s.Capture(ctx, region)
		if err != nil {
			return err
		}
		if err := onFrame(frame); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func fitsDisplay(region image.Rectangle, displays []Display) bool {
	for _, display := range displays {
		if region.Min.X >= display.Bounds.Min.X &&
			region.Min.Y >= display.Bounds.Min.Y &&
			region.Max.X <= display.Bounds.Max.X &&
			region.Max.Y <= display.Bounds.Max.Y {
			return true
		}
	}
	return false
}
