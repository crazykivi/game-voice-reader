package voices

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	manager, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if voice, err := manager.VoiceForCharacter("Jason"); err != nil || voice != DefaultJasonID {
		t.Fatalf("Jason voice = %d, error = %v", voice, err)
	}
	if voice, err := manager.VoiceForCharacter("Lucia"); err != nil || voice != DefaultLuciaID {
		t.Fatalf("Lucia voice = %d, error = %v", voice, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("settings file was not created: %v", err)
	}
}

func TestNPCVoicePersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	first, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	voice, err := first.VoiceForCharacter("Officer Vincent")
	if err != nil {
		t.Fatal(err)
	}

	second, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	reloadedVoice, err := second.VoiceForCharacter(" officer   vincent ")
	if err != nil {
		t.Fatal(err)
	}
	if reloadedVoice != voice {
		t.Fatalf("voice changed after reload: got %d, want %d", reloadedVoice, voice)
	}
}

func TestSetCharacterVoiceOverridesAssignment(t *testing.T) {
	manager, err := Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	if err := manager.SetCharacterVoice("Officer Vincent", 7); err != nil {
		t.Fatal(err)
	}
	voice, err := manager.VoiceForCharacter("OFFICER VINCENT")
	if err != nil {
		t.Fatal(err)
	}
	if voice != 7 {
		t.Fatalf("voice = %d, want 7", voice)
	}
}

func TestSetProtagonistVoice(t *testing.T) {
	manager, err := Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	if err := manager.SetProtagonistVoice("LUCIA", 1); err != nil {
		t.Fatal(err)
	}
	voice, err := manager.VoiceForCharacter("Lucia")
	if err != nil {
		t.Fatal(err)
	}
	if voice != 1 {
		t.Fatalf("Lucia voice = %d, want 1", voice)
	}
	if err := manager.SetCharacterVoice("Jason", 2); err == nil {
		t.Fatal("SetCharacterVoice() accepted a protagonist")
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	manager, err := Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := manager.VoiceForCharacter("  "); err == nil {
		t.Fatal("VoiceForCharacter() accepted an empty name")
	}
	if err := manager.SetCharacterVoice("NPC", VoiceCount); err == nil {
		t.Fatal("SetCharacterVoice() accepted an invalid voice ID")
	}
}

func TestSnapshotDoesNotExposeMutableState(t *testing.T) {
	manager, err := Load(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	snapshot := manager.Snapshot()
	snapshot.ProtagonistVoices["jason"] = 0
	snapshot.NPCVoicePool[0] = 9

	current := manager.Snapshot()
	if current.ProtagonistVoices["jason"] != DefaultJasonID {
		t.Fatal("snapshot modified manager protagonist settings")
	}
	if current.NPCVoicePool[0] != 0 {
		t.Fatal("snapshot modified manager NPC voice pool")
	}
}
