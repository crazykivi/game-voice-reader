package tts

import (
	"errors"
	"fmt"
	"strings"
)

const VoiceCount = 10

var ErrUnsupportedPlatform = errors.New("Supertonic TTS is supported only on Windows x64 with CGO enabled")

type Audio struct {
	Samples    []float32
	SampleRate int
}

type Config struct {
	ModelDir string
	Threads  int
	NumSteps int
}

type Engine interface {
	Synthesize(text string, speakerID int) (Audio, error)
	Close()
}

func normalizeConfig(config Config) (Config, error) {
	config.ModelDir = strings.TrimSpace(config.ModelDir)
	if config.ModelDir == "" {
		return Config{}, errors.New("model directory is required")
	}
	if config.Threads == 0 {
		config.Threads = 1
	}
	if config.Threads < 1 {
		return Config{}, errors.New("thread count must be at least 1")
	}
	if config.NumSteps == 0 {
		config.NumSteps = 8
	}
	if config.NumSteps < 1 {
		return Config{}, errors.New("generation steps must be at least 1")
	}
	return config, nil
}

func validateSpeakerID(speakerID int) error {
	if speakerID < 0 || speakerID >= VoiceCount {
		return fmt.Errorf("speaker ID must be between 0 and %d", VoiceCount-1)
	}
	return nil
}
