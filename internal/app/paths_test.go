package app

import (
	"path/filepath"
	"testing"
)

func TestPathsFromExecutableStayBesideExecutable(t *testing.T) {
	executable := filepath.Join("C:", "portable", "GameVoiceReader.exe")
	paths, err := PathsFromExecutable(executable)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(executable)
	want := map[string]string{
		"root":      root,
		"settings":  filepath.Join(root, "settings.json"),
		"voices":    filepath.Join(root, "voices.json"),
		"tesseract": filepath.Join(root, "ocr", "tesseract.exe"),
		"tessdata":  filepath.Join(root, "ocr", "tessdata"),
		"model": filepath.Join(root, "models", "tts",
			"sherpa-onnx-supertonic-3-tts-int8-2026-05-11"),
	}
	got := map[string]string{
		"root":      paths.Root,
		"settings":  paths.Settings,
		"voices":    paths.Voices,
		"tesseract": paths.Tesseract,
		"tessdata":  paths.Tessdata,
		"model":     paths.TTSModelDir,
	}
	for key, expected := range want {
		if got[key] != expected {
			t.Errorf("%s path = %q, want %q", key, got[key], expected)
		}
	}
}

func TestPathsFromExecutableRejectsEmptyPath(t *testing.T) {
	if _, err := PathsFromExecutable(""); err == nil {
		t.Fatal("expected empty executable path to be rejected")
	}
}
