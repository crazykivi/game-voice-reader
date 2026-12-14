package app

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/appsettings"
)

type blockingPipeline struct {
	started chan struct{}
}

func (p *blockingPipeline) Run(ctx context.Context, region image.Rectangle, interval time.Duration) error {
	close(p.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestControllerStartPauseAndClose(t *testing.T) {
	pipeline := &blockingPipeline{started: make(chan struct{})}
	controller, err := NewController(pipeline)
	if err != nil {
		t.Fatal(err)
	}
	region := appsettings.Region{X: 10, Y: 20, Width: 640, Height: 180}
	if err := controller.Start(region, 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pipeline.started:
	case <-time.After(time.Second):
		t.Fatal("pipeline did not start")
	}
	if !controller.Running() {
		t.Fatal("controller should report running")
	}
	if err := controller.Start(region, 250*time.Millisecond); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Start error = %v", err)
	}
	controller.Pause()
	if controller.Running() {
		t.Fatal("controller should be paused")
	}
	controller.Close()
	if err := controller.Start(region, 250*time.Millisecond); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close error = %v", err)
	}
}

func TestControllerRejectsInvalidRegion(t *testing.T) {
	controller, err := NewController(&blockingPipeline{started: make(chan struct{})})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	if err := controller.Start(appsettings.Region{}, time.Second); !errors.Is(err, ErrInvalidRegion) {
		t.Fatalf("Start error = %v", err)
	}
}

func TestControllerReportsPipelineFailure(t *testing.T) {
	want := errors.New("capture failed")
	controller, err := NewController(failingPipeline{err: want})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	if err := controller.Start(appsettings.Region{Width: 10, Height: 10}, time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-controller.Errors():
		if !errors.Is(got, want) {
			t.Fatalf("reported error = %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("pipeline error was not reported")
	}
}

type failingPipeline struct{ err error }

func (p failingPipeline) Run(context.Context, image.Rectangle, time.Duration) error {
	return p.err
}
