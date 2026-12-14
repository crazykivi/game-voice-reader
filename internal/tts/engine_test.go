package tts

import "testing"

func TestNormalizeConfigDefaults(t *testing.T) {
	config, err := normalizeConfig(Config{ModelDir: "models/tts"})
	if err != nil {
		t.Fatalf("normalizeConfig() error = %v", err)
	}
	if config.Threads != 1 {
		t.Fatalf("Threads = %d, want 1", config.Threads)
	}
	if config.NumSteps != 8 {
		t.Fatalf("NumSteps = %d, want 8", config.NumSteps)
	}
}

func TestNormalizeConfigRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		config Config
	}{
		{name: "missing model directory", config: Config{}},
		{name: "zero threads after explicit negative", config: Config{ModelDir: "model", Threads: -1}},
		{name: "invalid steps", config: Config{ModelDir: "model", NumSteps: -1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeConfig(test.config); err == nil {
				t.Fatal("normalizeConfig() error = nil, want error")
			}
		})
	}
}

func TestValidateSpeakerID(t *testing.T) {
	for _, id := range []int{0, 5, 9} {
		if err := validateSpeakerID(id); err != nil {
			t.Errorf("validateSpeakerID(%d) error = %v", id, err)
		}
	}
	for _, id := range []int{-1, 10} {
		if err := validateSpeakerID(id); err == nil {
			t.Errorf("validateSpeakerID(%d) error = nil, want error", id)
		}
	}
}
