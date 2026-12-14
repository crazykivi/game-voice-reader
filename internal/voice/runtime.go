package voice

import (
	"errors"
	"fmt"
	"strings"

	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voices"
)

const PreviewText = "Привет! Это пример озвучивания. Так будет звучать выбранный голос."

type AudioOutput interface {
	Play(tts.Audio) error
}

type Runtime struct {
	manager *voices.Manager
	engine  tts.Engine
}

func NewRuntime(manager *voices.Manager, engine tts.Engine) (*Runtime, error) {
	if manager == nil {
		return nil, errors.New("voice manager is required")
	}
	if engine == nil {
		return nil, errors.New("TTS engine is required")
	}
	return &Runtime{manager: manager, engine: engine}, nil
}

func (r *Runtime) PreviewVoice(speakerID int) (tts.Audio, error) {
	if r == nil || r.engine == nil {
		return tts.Audio{}, errors.New("voice runtime is not initialized")
	}
	if speakerID < 0 || speakerID >= tts.VoiceCount {
		return tts.Audio{}, fmt.Errorf("speaker ID must be between 0 and %d", tts.VoiceCount-1)
	}
	return r.engine.Synthesize(PreviewText, speakerID)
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
