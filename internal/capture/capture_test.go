package capture

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"
)

type fakeBackend struct {
	displays []Display
	image    *image.RGBA
	err      error
	calls    int
}

func (b *fakeBackend) Displays() ([]Display, error) {
	return append([]Display(nil), b.displays...), nil
}

func (b *fakeBackend) Capture(region image.Rectangle) (*image.RGBA, error) {
	b.calls++
	if b.err != nil {
		return nil, b.err
	}
	if b.image != nil {
		return b.image, nil
	}
	return image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy())), nil
}

func testService(b *fakeBackend) *Service {
	return &Service{backend: b}
}

func TestDisplaysReturnsCopy(t *testing.T) {
	bounds := image.Rect(0, 0, 1920, 1080)
	service := testService(&fakeBackend{displays: []Display{{Index: 0, Bounds: bounds}}})

	displays, err := service.Displays()
	if err != nil {
		t.Fatalf("Displays() error = %v", err)
	}
	displays[0].Bounds = image.Rectangle{}

	again, err := service.Displays()
	if err != nil {
		t.Fatalf("second Displays() error = %v", err)
	}
	if again[0].Bounds != bounds {
		t.Fatalf("backend display bounds were modified: %v", again[0].Bounds)
	}
}

func TestCaptureReturnsFrame(t *testing.T) {
	region := image.Rect(100, 200, 500, 350)
	b := &fakeBackend{displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 1920, 1080)}}}

	frame, err := testService(b).Capture(context.Background(), region)
	if err != nil {
		t.Fatalf("Capture() error = %v", err)
	}
	if frame.Image == nil || frame.Image.Bounds().Dx() != region.Dx() || frame.Image.Bounds().Dy() != region.Dy() {
		t.Fatalf("unexpected frame image bounds: %v", frame.Image.Bounds())
	}
	if frame.CapturedAt.IsZero() {
		t.Fatal("CapturedAt is zero")
	}
	if b.calls != 1 {
		t.Fatalf("Capture calls = %d, want 1", b.calls)
	}
}

func TestCaptureRejectsInvalidRegions(t *testing.T) {
	b := &fakeBackend{displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 1920, 1080)}}}
	service := testService(b)

	tests := []struct {
		name   string
		region image.Rectangle
		want   error
	}{
		{name: "empty", region: image.Rectangle{}, want: ErrInvalidRegion},
		{name: "outside display", region: image.Rect(1900, 1000, 2000, 1100), want: ErrRegionOutsideDisplay},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Capture(context.Background(), tt.region)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Capture() error = %v, want %v", err, tt.want)
			}
		})
	}
	if b.calls != 0 {
		t.Fatalf("backend Capture calls = %d, want 0", b.calls)
	}
}

func TestCaptureRejectsOversizedRegion(t *testing.T) {
	b := &fakeBackend{displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 6000, 6000)}}}

	_, err := testService(b).Capture(context.Background(), image.Rect(0, 0, 5000, 5000))
	if !errors.Is(err, ErrInvalidRegion) {
		t.Fatalf("Capture() error = %v, want ErrInvalidRegion", err)
	}
	if b.calls != 0 {
		t.Fatalf("backend Capture calls = %d, want 0", b.calls)
	}
}

func TestCaptureRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := &fakeBackend{displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 100, 100)}}}

	_, err := testService(b).Capture(ctx, image.Rect(0, 0, 10, 10))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Capture() error = %v, want context.Canceled", err)
	}
	if b.calls != 0 {
		t.Fatalf("backend Capture calls = %d, want 0", b.calls)
	}
}

func TestCapturePropagatesBackendError(t *testing.T) {
	want := errors.New("desktop capture failed")
	b := &fakeBackend{
		displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 100, 100)}},
		err:      want,
	}

	_, err := testService(b).Capture(context.Background(), image.Rect(0, 0, 10, 10))
	if !errors.Is(err, want) {
		t.Fatalf("Capture() error = %v, want wrapped backend error", err)
	}
}

func TestCaptureRejectsUnexpectedImageSize(t *testing.T) {
	b := &fakeBackend{
		displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 100, 100)}},
		image:    image.NewRGBA(image.Rect(0, 0, 5, 5)),
	}

	_, err := testService(b).Capture(context.Background(), image.Rect(0, 0, 10, 10))
	if err == nil {
		t.Fatal("Capture() error = nil, want dimension error")
	}
}

func TestRunCapturesUntilContextCanceled(t *testing.T) {
	b := &fakeBackend{displays: []Display{{Index: 0, Bounds: image.Rect(0, 0, 100, 100)}}}
	service := testService(b)
	ctx, cancel := context.WithCancel(context.Background())
	frames := 0

	err := service.Run(ctx, image.Rect(0, 0, 10, 10), time.Millisecond, func(Frame) error {
		frames++
		if frames == 2 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
	if frames != 2 {
		t.Fatalf("frame count = %d, want 2", frames)
	}
}

func TestRunValidatesArguments(t *testing.T) {
	service := testService(&fakeBackend{})
	callback := func(Frame) error { return nil }

	if err := service.Run(context.Background(), image.Rect(0, 0, 1, 1), 0, callback); !errors.Is(err, ErrInvalidInterval) {
		t.Fatalf("Run() error = %v, want ErrInvalidInterval", err)
	}
	if err := service.Run(context.Background(), image.Rect(0, 0, 1, 1), time.Second, nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("Run() error = %v, want ErrNilCallback", err)
	}
}
