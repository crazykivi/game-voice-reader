package app

import (
	"errors"
	"os"
	"path/filepath"
)

const ttsModelDirectory = "sherpa-onnx-supertonic-3-tts-int8-2026-05-11"

// Paths contains every runtime resource path relative to the portable app
// directory. It deliberately never consults user or system configuration dirs.
type Paths struct {
	Root         string
	Settings     string
	Voices       string
	Tesseract    string
	Tessdata     string
	TTSSModelDir string
}

func PathsFromExecutable(executable string) (Paths, error) {
	if executable == "" {
		return Paths{}, errors.New("executable path is required")
	}
	absolute, err := filepath.Abs(executable)
	if err != nil {
		return Paths{}, err
	}
	root := filepath.Dir(absolute)
	return Paths{
		Root:         root,
		Settings:     filepath.Join(root, "settings.json"),
		Voices:       filepath.Join(root, "voices.json"),
		Tesseract:    filepath.Join(root, "ocr", "tesseract.exe"),
		Tessdata:     filepath.Join(root, "ocr", "tessdata"),
		TTSSModelDir: filepath.Join(root, "models", "tts", ttsModelDirectory),
	}, nil
}

func PortablePaths() (Paths, error) {
	executable, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	return PathsFromExecutable(executable)
}
