//go:build windows && amd64 && cgo

package tts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

type Supertonic struct {
	mu     sync.Mutex
	engine *sherpa.OfflineTts
	steps  int
}

func NewSupertonic(config Config) (*Supertonic, error) {
	config, err := normalizeConfig(config)
	if err != nil {
		return nil, err
	}

	files := map[string]string{
		"duration predictor": "duration_predictor.int8.onnx",
		"text encoder":       "text_encoder.int8.onnx",
		"vector estimator":   "vector_estimator.int8.onnx",
		"vocoder":            "vocoder.int8.onnx",
		"TTS config":         "tts.json",
		"Unicode index":      "unicode_indexer.bin",
		"voice style":        "voice.bin",
	}
	paths := make(map[string]string, len(files))
	for name, filename := range files {
		path := filepath.Join(config.ModelDir, filename)
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("missing Supertonic %s file %q: %w", name, path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("Supertonic %s path is not a regular file: %q", name, path)
		}
		paths[name] = path
	}

	sherpaConfig := sherpa.OfflineTtsConfig{
		Model: sherpa.OfflineTtsModelConfig{
			Supertonic: sherpa.OfflineTtsSupertonicModelConfig{
				DurationPredictor: paths["duration predictor"],
				TextEncoder:       paths["text encoder"],
				VectorEstimator:   paths["vector estimator"],
				Vocoder:           paths["vocoder"],
				TtsJson:           paths["TTS config"],
				UnicodeIndexer:    paths["Unicode index"],
				VoiceStyle:        paths["voice style"],
			},
			NumThreads: config.Threads,
			Provider:   "cpu",
			Debug:      0,
		},
		MaxNumSentences: 1,
	}

	engine := sherpa.NewOfflineTts(&sherpaConfig)
	if engine == nil {
		return nil, errors.New("sherpa-onnx failed to initialize Supertonic 3")
	}
	return &Supertonic{engine: engine, steps: config.NumSteps}, nil
}

func (s *Supertonic) Synthesize(text string, speakerID int) (Audio, error) {
	if s == nil {
		return Audio{}, errors.New("Supertonic engine is nil")
	}
	if err := validateSpeakerID(speakerID); err != nil {
		return Audio{}, err
	}
	if strings.TrimSpace(text) == "" {
		return Audio{}, errors.New("text must not be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine == nil {
		return Audio{}, errors.New("Supertonic engine is closed")
	}

	generationConfig := sherpa.GenerationConfig{
		Sid:          speakerID,
		NumSteps:     s.steps,
		Speed:        1.0,
		SilenceScale: 0.2,
		Extra:        json.RawMessage(`{"lang":"ru"}`),
	}
	result := s.engine.GenerateWithConfig(text, &generationConfig, nil)
	if result == nil || len(result.Samples) == 0 || result.SampleRate <= 0 {
		return Audio{}, errors.New("Supertonic returned empty audio")
	}

	return Audio{
		Samples:    append([]float32(nil), result.Samples...),
		SampleRate: result.SampleRate,
	}, nil
}

func (s *Supertonic) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine != nil {
		sherpa.DeleteOfflineTts(s.engine)
		s.engine = nil
	}
}
