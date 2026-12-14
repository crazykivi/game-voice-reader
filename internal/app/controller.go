package app

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/appsettings"
)

var (
	ErrAlreadyRunning = errors.New("capture is already running")
	ErrClosed         = errors.New("application controller is closed")
	ErrInvalidRegion  = errors.New("a valid capture region must be selected first")
)

type Pipeline interface {
	Run(context.Context, image.Rectangle, time.Duration) error
}

type Controller struct {
	pipeline  Pipeline
	mu        sync.Mutex
	cancel    context.CancelFunc
	done      chan struct{}
	closed    bool
	errors    chan error
	closeOnce sync.Once
}

func NewController(pipeline Pipeline) (*Controller, error) {
	if pipeline == nil {
		return nil, errors.New("pipeline is required")
	}
	return &Controller{pipeline: pipeline, errors: make(chan error, 1)}, nil
}

func (c *Controller) Errors() <-chan error {
	if c == nil {
		return nil
	}
	return c.errors
}

func (c *Controller) Start(region appsettings.Region, interval time.Duration) error {
	if c == nil {
		return errors.New("application controller is not initialized")
	}
	if !region.Valid() {
		return ErrInvalidRegion
	}
	if interval <= 0 {
		return errors.New("capture interval must be positive")
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	if c.cancel != nil {
		c.mu.Unlock()
		return ErrAlreadyRunning
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.cancel, c.done = cancel, done
	rect := image.Rect(region.X, region.Y, region.X+region.Width, region.Y+region.Height)
	c.mu.Unlock()

	go func() {
		err := c.pipeline.Run(ctx, rect, interval)
		if err != nil && !errors.Is(err, context.Canceled) {
			select {
			case c.errors <- err:
			default:
			}
		}
		c.mu.Lock()
		if c.done == done {
			c.cancel = nil
			c.done = nil
		}
		c.mu.Unlock()
		close(done)
	}()
	return nil
}

func (c *Controller) Pause() {
	if c == nil {
		return
	}
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	if cancel != nil {
		cancel()
	}
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (c *Controller) Running() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancel != nil
}

func (c *Controller) Close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		cancel, done := c.cancel, c.done
		if cancel != nil {
			cancel()
		}
		c.mu.Unlock()
		if done != nil {
			<-done
		}
		close(c.errors)
	})
}
