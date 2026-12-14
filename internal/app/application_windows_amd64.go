//go:build windows && amd64 && cgo

package app

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/appsettings"
	"github.com/crazykivi/game-voice-reader/internal/audio"
	"github.com/crazykivi/game-voice-reader/internal/capture"
	"github.com/crazykivi/game-voice-reader/internal/dialogue"
	"github.com/crazykivi/game-voice-reader/internal/ocr"
	"github.com/crazykivi/game-voice-reader/internal/pipeline"
	"github.com/crazykivi/game-voice-reader/internal/tts"
	"github.com/crazykivi/game-voice-reader/internal/voice"
	"github.com/crazykivi/game-voice-reader/internal/voices"
)

type Application struct {
	closeOnce  sync.Once
	Paths      Paths
	Settings   appsettings.Settings
	Voices     *voices.Manager
	Voice      *voice.Runtime
	Player     *audio.Player
	Dialogue   *dialogue.Coordinator
	Pipeline   *pipeline.Service
	Controller *Controller
}

func NewPortableApplication() (*Application, error) {
	paths, err := PortablePaths()
	if err != nil {
		return nil, fmt.Errorf("resolve portable application paths: %w", err)
	}
	return NewApplicationAt(paths)
}

func NewApplicationAt(paths Paths) (*Application, error) {
	settings, err := appsettings.Load(paths.Settings)
	if err != nil {
		return nil, err
	}
	manager, err := voices.Load(paths.Voices)
	if err != nil {
		return nil, fmt.Errorf("load portable voice settings: %w", err)
	}
	engine, err := tts.NewSupertonic(tts.Config{ModelDir: paths.TTSModelDir, Threads: 1, NumSteps: 8})
	if err != nil {
		return nil, fmt.Errorf("initialize local Russian TTS: %w", err)
	}
	runtime, err := voice.NewRuntime(manager, engine)
	if err != nil {
		engine.Close()
		return nil, err
	}
	player, err := audio.NewPlayer(audio.Config{})
	if err != nil {
		runtime.Close()
		return nil, err
	}
	recognizer, err := ocr.New(ocr.Config{
		Executable:  paths.Tesseract,
		TessdataDir: paths.Tessdata,
		Language:    "rus",
		Timeout:     3 * time.Second,
	})
	if err != nil {
		player.Close()
		runtime.Close()
		return nil, fmt.Errorf("initialize portable Russian OCR: %w", err)
	}
	coordinator, err := dialogue.NewCoordinator(runtime, player, dialogue.Config{})
	if err != nil {
		player.Close()
		runtime.Close()
		return nil, err
	}
	pipe, err := pipeline.New(capture.New(), recognizer, coordinator)
	if err != nil {
		coordinator.Close()
		player.Close()
		runtime.Close()
		return nil, err
	}
	controller, err := NewController(pipe)
	if err != nil {
		coordinator.Close()
		player.Close()
		runtime.Close()
		return nil, err
	}
	return &Application{
		Paths: paths, Settings: settings, Voices: manager, Voice: runtime,
		Player: player, Dialogue: coordinator, Pipeline: pipe, Controller: controller,
	}, nil
}

func (a *Application) SaveSettings(settings appsettings.Settings) error {
	if a == nil {
		return errors.New("application is not initialized")
	}
	if err := appsettings.Save(a.Paths.Settings, settings); err != nil {
		return err
	}
	a.Settings = settings
	return nil
}

func (a *Application) ApplyVoice(character string, speakerID int) error {
	if a == nil || a.Voice == nil {
		return errors.New("application is not initialized")
	}
	return a.Voice.ApplyProtagonistVoice(character, speakerID)
}

func (a *Application) WarmupPreviewVoices() {
	if a == nil || a.Voice == nil || a.Voices == nil {
		return
	}
	_ = a.Voice.WarmupPreviewVoices(0, 1, 2, 3, 4, 5, 6, 7, 8, 9)
}

func (a *Application) PreviewVoice(speakerID int) error {
	if a == nil || a.Voice == nil || a.Player == nil {
		return errors.New("application is not initialized")
	}
	return a.Voice.PreviewAndPlay(speakerID, a.Player)
}

func (a *Application) Close() {
	if a == nil {
		return
	}
	a.closeOnce.Do(func() {
		if a.Controller != nil {
			a.Controller.Pause()
			a.Controller.Close()
		}
		if a.Dialogue != nil {
			a.Dialogue.Close()
		}
		if a.Voice != nil {
			a.Voice.Close()
		}
		if a.Player != nil {
			a.Player.Close()
		}
	})
}
