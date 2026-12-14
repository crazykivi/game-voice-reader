package dialogue

import (
	"sync"
	"testing"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/tts"
)

type fakeSpeaker struct {
	mu      sync.Mutex
	calls   []string
	release <-chan struct{}
}

func (f *fakeSpeaker) SynthesizeCharacter(name, text string) (tts.Audio, error) {
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	f.calls = append(f.calls, name+":"+text)
	f.mu.Unlock()
	return tts.Audio{Samples: make([]float32, 1000), SampleRate: 1000}, nil
}

func (f *fakeSpeaker) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

type testAudioOutput struct {
	mu      sync.Mutex
	started []time.Time
}

func (o *testAudioOutput) Play(_ tts.Audio) error {
	o.mu.Lock()
	o.started = append(o.started, time.Now())
	o.mu.Unlock()
	return nil
}

func (o *testAudioOutput) snapshot() []time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]time.Time(nil), o.started...)
}

func TestCoordinatorQueuesConfirmedUtterances(t *testing.T) {
	speaker := &fakeSpeaker{}
	output := &testAudioOutput{}
	coordinator, err := NewCoordinator(speaker, output, Config{QueueSize: 4, MinStagger: time.Millisecond, OverlapStartRatio: 0.1})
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

	waitForPlays(t, output, 1)
	got := speaker.snapshot()
	if len(got) != 1 || got[0] != "Jason:Я уже здесь." {
		t.Fatalf("unexpected synthesized utterances: %v", got)
	}
}

func TestCoordinatorDoesNotBlockFrameSubmissionDuringSynthesis(t *testing.T) {
	release := make(chan struct{})
	speaker := &fakeSpeaker{release: release}
	output := &testAudioOutput{}
	coordinator, err := NewCoordinator(speaker, output, Config{QueueSize: 4})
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
		t.Fatalf("synthesized count = %d, want 2 confirmed utterances", len(got))
	}
}

func TestCoordinatorStaggersAndLimitsOverlappingPlayback(t *testing.T) {
	speaker := &fakeSpeaker{}
	output := &testAudioOutput{}
	coordinator, err := NewCoordinator(speaker, output, Config{
		QueueSize:             4,
		MaxSimultaneousVoices: 2,
		OverlapStartRatio:     0.65,
		MinStagger:            100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	lines := []string{"Jason: Первая реплика.", "Lucia: Вторая реплика.", "Guard: Третья реплика."}
	coordinator.SubmitFrame(lines)
	if count, err := coordinator.SubmitFrame(lines); err != nil || count != 3 {
		t.Fatalf("confirmed count = (%d, %v), want (3, nil)", count, err)
	}

	waitForPlays(t, output, 3)
	coordinator.Close()

	starts := output.snapshot()
	if len(starts) != 3 {
		t.Fatalf("play count = %d, want 3", len(starts))
	}
	if elapsed := starts[1].Sub(starts[0]); elapsed < 640*time.Millisecond {
		t.Fatalf("second voice started after %s, want at least 650ms", elapsed)
	}
	if elapsed := starts[2].Sub(starts[0]); elapsed < 990*time.Millisecond {
		t.Fatalf("third voice started after %s, want first voice to finish", elapsed)
	}
}

func TestCoordinatorValidatesDependenciesAndClosedState(t *testing.T) {
	if _, err := NewCoordinator(nil, &testAudioOutput{}, Config{}); err == nil {
		t.Fatal("expected missing runtime error")
	}
	if _, err := NewCoordinator(&fakeSpeaker{}, nil, Config{}); err == nil {
		t.Fatal("expected missing audio output error")
	}
	if _, err := NewCoordinator(&fakeSpeaker{}, &testAudioOutput{}, Config{QueueSize: -1}); err == nil {
		t.Fatal("expected invalid queue size error")
	}

	coordinator, err := NewCoordinator(&fakeSpeaker{}, &testAudioOutput{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	coordinator.Close()
	if _, err := coordinator.SubmitFrame(nil); err != ErrClosed {
		t.Fatalf("SubmitFrame error = %v, want ErrClosed", err)
	}
}

func waitForPlays(t *testing.T, output *testAudioOutput, count int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if len(output.snapshot()) >= count {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d audio plays", count)
}
