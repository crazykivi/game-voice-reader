package voice

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voices"
)

type fakeEngine struct {
	text      string
	speakerID int
	closed    bool
	err       error
}

func (f *fakeEngine) Synthesize(text string, speakerID int) (tts.Audio, error) {
	f.text = text
	f.speakerID = speakerID
	if f.err != nil {
		return tts.Audio{}, f.err
	}
	return tts.Audio{Samples: []float32{0.1, -0.1}, SampleRate: 24000}, nil
}

func (f *fakeEngine) Close() {
	f.closed = true
}

func newTestRuntime(t *testing.T) (*Runtime, *voices.Manager, *fakeEngine) {
	t.Helper()
	manager, err := voices.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{}
	runtime, err := NewRuntime(manager, engine)
	if err != nil {
		t.Fatal(err)
	}
	return runtime, manager, engine
}

func TestPreviewVoiceUsesSelectedIDWithoutChangingSettings(t *testing.T) {
	runtime, manager, engine := newTestRuntime(t)
	before := manager.Snapshot()

	audio, err := runtime.PreviewVoice(7)
	if err != nil {
		t.Fatal(err)
	}
	if audio.SampleRate != 24000 || len(audio.Samples) != 2 {
		t.Fatalf("unexpected preview audio: %+v", audio)
	}
	if engine.speakerID != 7 || engine.text != PreviewText {
		t.Fatalf("unexpected synthesis request: text=%q speaker=%d", engine.text, engine.speakerID)
	}
	if after := manager.Snapshot(); !reflect.DeepEqual(before, after) {
		t.Fatalf("preview changed saved voice settings: before=%+v after=%+v", before, after)
	}
}

func TestPreviewVoiceRejectsInvalidSpeakerID(t *testing.T) {
	runtime, _, engine := newTestRuntime(t)
	for _, speakerID := range []int{-1, tts.VoiceCount} {
		if _, err := runtime.PreviewVoice(speakerID); err == nil {
			t.Fatalf("expected speaker ID %d to be rejected", speakerID)
		}
	}
	if engine.text != "" {
		t.Fatal("invalid preview request reached TTS engine")
	}
}

func TestApplyProtagonistVoicePersistsSelection(t *testing.T) {
	runtime, manager, _ := newTestRuntime(t)
	if err := runtime.ApplyProtagonistVoice("Jason", 4); err != nil {
		t.Fatal(err)
	}
	if got := manager.Snapshot().ProtagonistVoices["jason"]; got != 4 {
		t.Fatalf("Jason voice = %d, want 4", got)
	}
}

func TestPreviewCharacterVoiceDoesNotApplySelection(t *testing.T) {
	runtime, manager, engine := newTestRuntime(t)
	if _, err := runtime.PreviewCharacterVoice("Jason", 8); err != nil {
		t.Fatal(err)
	}
	if engine.speakerID != 8 {
		t.Fatalf("preview speaker = %d, want 8", engine.speakerID)
	}
	if got := manager.Snapshot().ProtagonistVoices["jason"]; got != voices.DefaultJasonID {
		t.Fatalf("preview changed Jason voice to %d", got)
	}
}

func TestSynthesizeCharacterUsesStableManagerAssignment(t *testing.T) {
	runtime, manager, engine := newTestRuntime(t)
	expected, err := manager.VoiceForCharacter("Officer Doe")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := runtime.SynthesizeCharacter("Officer Doe", "Проверка связи.")
	if err != nil {
		t.Fatal(err)
	}
	if len(audio.Samples) == 0 || engine.speakerID != expected {
		t.Fatalf("synthesis used speaker %d, want %d", engine.speakerID, expected)
	}
	if engine.text != "Проверка связи." {
		t.Fatalf("synthesis text = %q", engine.text)
	}
}

func TestRuntimeRejectsInvalidConstruction(t *testing.T) {
	manager, err := voices.Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewRuntime(nil, &fakeEngine{}); err == nil {
		t.Fatal("expected missing manager error")
	}
	if _, err := NewRuntime(manager, nil); err == nil {
		t.Fatal("expected missing engine error")
	}
}

func TestRuntimePropagatesSynthesisError(t *testing.T) {
	runtime, _, engine := newTestRuntime(t)
	expected := errors.New("synthesis failed")
	engine.err = expected
	_, err := runtime.PreviewVoice(2)
	if !errors.Is(err, expected) {
		t.Fatalf("error = %v, want %v", err, expected)
	}
}

func TestCloseReleasesEngine(t *testing.T) {
	runtime, _, engine := newTestRuntime(t)
	runtime.Close()
	if !engine.closed {
		t.Fatal("expected engine to be closed")
	}
}
