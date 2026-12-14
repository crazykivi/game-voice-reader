package appsettings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const Version = 1

type Region struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r Region) Valid() bool {
	return r.Width > 0 && r.Height > 0
}

type Settings struct {
	Version       int    `json:"version"`
	Region        Region `json:"region"`
	CaptureMillis int    `json:"capture_interval_ms"`
}

func Default() Settings {
	return Settings{Version: Version, CaptureMillis: 250}
}

func Load(path string) (Settings, error) {
	if path == "" {
		return Settings{}, errors.New("settings path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			settings := Default()
			if saveErr := Save(path, settings); saveErr != nil {
				return Settings{}, fmt.Errorf("create portable application settings: %w", saveErr)
			}
			return settings, nil
		}
		return Settings{}, fmt.Errorf("read application settings: %w", err)
	}
	settings := Default()
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, fmt.Errorf("decode application settings: %w", err)
	}
	if settings.Version != Version {
		return Settings{}, fmt.Errorf("unsupported application settings version %d", settings.Version)
	}
	if settings.CaptureMillis < 100 || settings.CaptureMillis > 5000 {
		return Settings{}, errors.New("capture interval must be between 100 and 5000 milliseconds")
	}
	if settings.Region.Width < 0 || settings.Region.Height < 0 {
		return Settings{}, errors.New("capture region dimensions must not be negative")
	}
	return settings, nil
}

func Save(path string, settings Settings) error {
	if path == "" {
		return errors.New("settings path is required")
	}
	if settings.Version == 0 {
		settings.Version = Version
	}
	if settings.Version != Version {
		return fmt.Errorf("unsupported application settings version %d", settings.Version)
	}
	if settings.CaptureMillis < 100 || settings.CaptureMillis > 5000 {
		return errors.New("capture interval must be between 100 and 5000 milliseconds")
	}
	if settings.Region.Width < 0 || settings.Region.Height < 0 {
		return errors.New("capture region dimensions must not be negative")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode application settings: %w", err)
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write temporary application settings: %w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("replace application settings: %w", err)
	}
	return nil
}
