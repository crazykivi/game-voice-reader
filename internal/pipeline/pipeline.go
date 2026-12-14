package pipeline

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/capture"
	"github.com/crazykivi/game-voice-reader/internal/dialogue"
	"github.com/crazykivi/game-voice-reader/internal/subtitles"
)

type Recognizer interface {
	Recognize(context.Context, image.Image) ([]string, error)
}

type FrameResult struct {
	RecognizedLines int
	QueuedUtterances int
	Dropped bool
}

type Service struct {
	capture *capture.Service
	ocr Recognizer
	dialogue *dialogue.Coordinator
}

func New(captureService *capture.Service, recognizer Recognizer, coordinator *dialogue.Coordinator) (*Service, error) {
	if captureService == nil {
		return nil, errors.New("screen capture service is required")
	}
	if recognizer == nil {
		return nil, errors.New("OCR recognizer is required")
	}
	if coordinator == nil {
		return nil, errors.New("dialogue coordinator is required")
	}
	return &Service{capture: captureService, ocr: recognizer, dialogue: coordinator}, nil
}

// ProcessFrame recognizes one captured image and submits its text to the
// dialogue tracker. A full speech queue drops this observation without
// stopping screen capture.
func (s *Service) ProcessFrame(ctx context.Context, img image.Image) (FrameResult, error) {
	if s == nil || s.ocr == nil || s.dialogue == nil {
		return FrameResult{}, errors.New("pipeline service is not initialized")
	}
	if ctx == nil {
		return FrameResult{}, errors.New("pipeline context is required")
	}
	if err := ctx.Err(); err != nil {
		return FrameResult{}, err
	}
	if img == nil || img.Bounds().Empty() {
		return FrameResult{}, errors.New("captured image is empty")
	}

	lines, err := s.ocr.Recognize(ctx, img)
	if err != nil {
		return FrameResult{}, fmt.Errorf("recognize captured frame: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return FrameResult{}, err
	}

	result := FrameResult{RecognizedLines: len(lines)}
	if len(lines) == 0 {
		return result, nil
	}

	queued, err := s.dialogue.SubmitFrame(lines)
	if errors.Is(err, dialogue.ErrQueueFull) {
		result.Dropped = true
		return result, nil
	}
	if err != nil {
		return FrameResult{}, fmt.Errorf("submit recognized dialogue: %w", err)
	}
	result.QueuedUtterances = queued
	return result, nil
}

// Run captures the selected region at the requested interval. OCR is performed
// synchronously per frame, so frames never accumulate in a separate OCR queue.
func (s *Service) Run(ctx context.Context, region image.Rectangle, interval time.Duration) error {
	if s == nil || s.capture == nil {
		return errors.New("pipeline capture service is not initialized")
	}
	if ctx == nil {
		return errors.New("pipeline context is required")
	}
	return s.capture.Run(ctx, region, interval, func(frame capture.Frame) error {
		_, err := s.ProcessFrame(ctx, frame.Image)
		return err
	})
}

// Errors exposes asynchronous speech synthesis and playback errors.
func (s *Service) Errors() <-chan error {
	if s == nil || s.dialogue == nil {
		return nil
	}
	return s.dialogue.Errors()
}

// Stop closes no dependencies; their lifecycle remains owned by the caller.
// This keeps the pipeline reusable when the UI pauses and resumes capture.
var _ Recognizer = (subtitlesRecognizer)(nil)

type subtitlesRecognizer struct{}

func (subtitlesRecognizer) Recognize(context.Context, image.Image) ([]string, error) {
	return nil, nil
}
