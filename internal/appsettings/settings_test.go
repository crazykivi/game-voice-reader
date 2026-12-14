package appsettings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileCreatesPortableDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != Version || got.CaptureMillis != 250 {
		t.Fatalf("defaults = %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("default settings were not created beside the application: %v", err)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portable", "settings.json")
	want := Settings{
		Version:       Version,
		Region:        Region{X: 120, Y: 80, Width: 640, Height: 180},
		CaptureMillis: 500,
	}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("loaded = %+v, want %+v", got, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("settings file was not created at the explicit path: %v", err)
	}
}

func TestLoadRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"capture_interval_ms":250}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected unsupported version error")
	}
}

func TestSaveRejectsInvalidInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := Save(path, Settings{Version: Version, CaptureMillis: 20}); err == nil {
		t.Fatal("expected invalid interval error")
	}
}

func TestSaveRejectsNegativeRegion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := Save(path, Settings{
		Version:       Version,
		Region:        Region{Width: -1, Height: 10},
		CaptureMillis: 250,
	}); err == nil {
		t.Fatal("expected invalid region error")
	}
}
