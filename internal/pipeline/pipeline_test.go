package pipeline

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/dialogue"
	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voice"
)

type fakeRecognizer struct {
	lines []string
	err error
	calls int
}

func (f *fakeRecognizer) Recognize(context.Context, image.Image) ([]string, error) {
	f.calls++
	return append([]string(nil), f.lines...), f.err
}

type fakeSpeaker struct {
	spoken chan string
}

func (f *fakeSpeaker) SpeakCharacter(name, text string, _ voice.AudioOutput) error {
	f.spoken <- name + ": " + text
	return nil
}

type fakeOutput struct{}

func (fakeOutput) Play(tts.Audio) error { return nil }

func newTestService(t *testing.T, recognizer Recognizer) (*Service, *fakeSpeaker) {
	t.Helper()
	speaker := &fakeSpeaker{spoken: make(chan string, 4)}
	coordinator, err := dialogue.NewCoordinator(speaker, fakeOutput{}, dialogue.Config{QueueSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(coordinator.Close)
	service, err := New(nil, recognizer, coordinator)
	if err != nil && !errors.Is(err, errors.New("screen capture service is required")) {
		// ProcessFrame does not require the capture dependency.
		t.Fatal(err)
	}
	if service == nil {
		service = &Service{ocr: recognizer, dialogue: coordinator}
	}
	return service, speaker
}

func testImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	img.Set(0, 0, color.White)
	return img
}

func TestProcessFrameConfirmsAndQueuesDialogue(t *testing.T) {
	recognizer := &fakeRecognizer{lines: []string{"Jason: Привет, как дела?"}}
	service, speaker := newTestService(t, recognizer)

	first, err := service.ProcessFrame(context.Background(), testImage())
	if err != nil {
		t.Fatal(err)
	}
	if first.RecognizedLines != 1 || first.QueuedUtterances != 0 {
		t.Fatalf("first frame = %+v", first)
	}

	second, err := service.ProcessFrame(context.Background(), testImage())
	if err != nil {
		t.Fatal(err)
	}
	if second.QueuedUtterances != 1 {
		t.Fatalf("second frame = %+v", second)
	}

	select {
	case got := <-speaker.spoken:
		if got != "Jason: Привет, как дела?" {
			t.Fatalf("spoken = %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("confirmed dialogue was not spoken")
	}
	if recognizer.calls != 2 {
		t.Fatalf("recognizer calls = %d, want 2", recognizer.calls)
	}
}

func TestProcessFrameEmptyOCRDoesNotSubmit(t *testing.T) {
	service, _ := newTestService(t, &fakeRecognizer{})
	result, err := service.ProcessFrame(context.Background(), testImage())
	if err != nil {
		t.Fatal(err)
	}
	if result.RecognizedLines != 0 || result.QueuedUtterances != 0 || result.Dropped {
		t.Fatalf("result = %+v", result)
	}
}

func TestProcessFramePropagatesOCRError(t *testing.T) {
	service, _ := newTestService(t, &fakeRecognizer{err: errors.New("tesseract failed")})
	_, err := service.ProcessFrame(context.Background(), testImage())
	if err == nil || !strings.Contains(err.Error(), "tesseract failed") {
		t.Fatalf("error = %v", err)
	}
}

func TestProcessFrameRejectsInvalidInput(t *testing.T) {
	service, _ := newTestService(t, &fakeRecognizer{})
	if _, err := service.ProcessFrame(context.Background(), nil); err == nil {
		t.Fatal("expected empty image error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.ProcessFrame(ctx, testImage()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
}
