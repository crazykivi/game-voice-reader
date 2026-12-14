package voice

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voices"
)

const PreviewText = "Привет! Это пример озвучивания. Так будет звучать выбранный голос."

type AudioOutput interface {
	Play(tts.Audio) error
}

type Runtime struct {
	manager    *voices.Manager
	engine     tts.Engine
	previewMu  sync.RWMutex
	previews   map[int]tts.Audio
}

func NewRuntime(manager *voices.Manager, engine tts.Engine) (*Runtime, error) {
	if manager == nil {
		return nil, errors.New("voice manager is required")
	}
	if engine == nil {
		return nil, errors.New("TTS engine is required")
	}
	return &Runtime{manager: manager, engine: engine, previews: make(map[int]tts.Audio)}, nil
}

func (r *Runtime) PreviewVoice(speakerID int) (tts.Audio, error) {
	if r == nil || r.engine == nil {
		return tts.Audio{}, errors.New("voice runtime is not initialized")
	}
	if speakerID < 0 || speakerID >= tts.VoiceCount {
		return tts.Audio{}, fmt.Errorf("speaker ID must be between 0 and %d", tts.VoiceCount-1)
	}
	r.previewMu.RLock()
	cached, ok := r.previews[speakerID]
	r.previewMu.RUnlock()
	if ok {
		return cached, nil
	}
	return r.engine.Synthesize(PreviewText, speakerID)
}

func (r *Runtime) WarmupPreviewVoices(speakerIDs ...int) error {
	if r == nil || r.engine == nil {
		return errors.New("voice runtime is not initialized")
	}
	for _, speakerID := range speakerIDs {
		if speakerID < 0 || speakerID >= tts.VoiceCount {
			return fmt.Errorf("speaker ID must be between 0 and %d", tts.VoiceCount-1)
		}
		r.previewMu.RLock()
		_, ok := r.previews[speakerID]
		r.previewMu.RUnlock()
		if ok {
			continue
		}
		audio, err := r.engine.Synthesize(PreviewText, speakerID)
		if err != nil {
			return fmt.Errorf("warm up voice %d: %w", speakerID, err)
		}
		r.previewMu.Lock()
		r.previews[speakerID] = audio
		r.previewMu.Unlock()
	}
	return nil
}

func (r *Runtime) PreviewAndPlay(speakerID int, output AudioOutput) error {
	if output == nil {
		return errors.New("audio output is required")
	}
	audio, err := r.PreviewVoice(speakerID)
	if err != nil {
		return err
	}
	return output.Play(audio)
}

func (r *Runtime) ApplyProtagonistVoice(name string, speakerID int) error {
	if r == nil || r.manager == nil {
		return errors.New("voice runtime is not initialized")
	}
	return r.manager.SetProtagonistVoice(name, speakerID)
}

func (r *Runtime) PreviewCharacterVoice(name string, speakerID int) (tts.Audio, error) {
	if strings.TrimSpace(name) == "" {
		return tts.Audio{}, errors.New("character name is required")
	}
	return r.PreviewVoice(speakerID)
}

func (r *Runtime) SynthesizeCharacter(name, text string) (tts.Audio, error) {
	if r == nil || r.manager == nil || r.engine == nil {
		return tts.Audio{}, errors.New("voice runtime is not initialized")
	}
	if strings.TrimSpace(text) == "" {
		return tts.Audio{}, errors.New("text must not be empty")
	}
	speakerID, err := r.manager.VoiceForCharacter(name)
	if err != nil {
		return tts.Audio{}, err
	}
	return r.engine.Synthesize(text, speakerID)
}

func (r *Runtime) SpeakCharacter(name, text string, output AudioOutput) error {
	if output == nil {
		return errors.New("audio output is required")
	}
	audio, err := r.SynthesizeCharacter(name, text)
	if err != nil {
		return err
	}
	return output.Play(audio)
}

func (r *Runtime) Close() {
	if r != nil && r.engine != nil {
		r.engine.Close()
	}
}
