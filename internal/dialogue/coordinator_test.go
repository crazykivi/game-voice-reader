package dialogue

import (
	"sync"
	"testing"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voice"
)

type fakeSpeaker struct {
	mu      sync.Mutex
	calls   []string
	release <-chan struct{}
}

func (f *fakeSpeaker) SpeakCharacter(name, text string, _ voice.AudioOutput) error {
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	f.calls = append(f.calls, name+":"+text)
	f.mu.Unlock()
	return nil
}

func (f *fakeSpeaker) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

type testAudioOutput struct{}

func (testAudioOutput) Play(_ tts.Audio) error { return nil }

func TestCoordinatorQueuesConfirmedUtterances(t *testing.T) {
	speaker := &fakeSpeaker{}
	coordinator, err := NewCoordinator(speaker, testAudioOutput{}, Config{QueueSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer coordinator.Close()

	lines := []string{"Jason: Я уже здесь."}
	if count, err := coordinator.SubmitFrame(lines); err != nil || count != 0 {
		t.Fatalf("first frame = (%d, %v), want (0, nil)", count, err)
	}
	if count, err := coordinator.SubmitFrame(lines); err != nil || count != 1 {
		t.Fatalf("second frame = (%d, %v), want (1, nil)", count, err)
	}

	waitForCalls(t, speaker, 1)
	got := speaker.snapshot()
	if got[0] != "Jason:Я уже здесь." {
		t.Fatalf("unexpected spoken utterance: %q", got[0])
	}
}

func TestCoordinatorDoesNotBlockFrameSubmissionDuringSynthesis(t *testing.T) {
	release := make(chan struct{})
	speaker := &fakeSpeaker{release: release}
	coordinator, err := NewCoordinator(speaker, testAudioOutput{}, Config{QueueSize: 4})
	if err != nil {
		t.Fatal(err)
	}

	jason := []string{"Jason: Первая реплика."}
	coordinator.SubmitFrame(jason)
	coordinator.SubmitFrame(jason)

	lucia := []string{"Lucia: Вторая реплика."}
	coordinator.SubmitFrame(lucia)
	if count, err := coordinator.SubmitFrame(lucia); err != nil || count != 1 {
		t.Fatalf("second Lucia frame = (%d, %v), want (1, nil)", count, err)
	}

	start := time.Now()
	if _, err := coordinator.SubmitFrame([]string{"Jason: Третья реплика."}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("frame submission blocked for %s", elapsed)
	}

	close(release)
	coordinator.Close()
	if got := speaker.snapshot(); len(got) != 2 {
		t.Fatalf("spoken count = %d, want 2 confirmed utterances", len(got))
	}
}

func TestCoordinatorValidatesDependenciesAndClosedState(t *testing.T) {
	if _, err := NewCoordinator(nil, testAudioOutput{}, Config{}); err == nil {
		t.Fatal("expected missing runtime error")
	}
	if _, err := NewCoordinator(&fakeSpeaker{}, nil, Config{}); err == nil {
		t.Fatal("expected missing output error")
	}
	if _, err := NewCoordinator(&fakeSpeaker{}, testAudioOutput{}, Config{QueueSize: -1}); err == nil {
		t.Fatal("expected invalid queue size error")
	}

	coordinator, err := NewCoordinator(&fakeSpeaker{}, testAudioOutput{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	coordinator.Close()
	if _, err := coordinator.SubmitFrame(nil); err != ErrClosed {
		t.Fatalf("SubmitFrame error = %v, want ErrClosed", err)
	}
}

func waitForCalls(t *testing.T, speaker *fakeSpeaker, count int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(speaker.snapshot()) >= count {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d speaker calls", count)
}
