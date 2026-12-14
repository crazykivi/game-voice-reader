package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestResampleLinearDoublesSampleCount(t *testing.T) {
	got := resampleLinear([]float32{0, 1, 0}, 24000, 48000)
	if len(got) != 5 {
		t.Fatalf("got %d samples, want 5: %v", len(got), got)
	}
	want := []float32{0, 0.5, 1, 0.5, 0}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 0.0001 {
			t.Fatalf("sample %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestResampleSameRateCopiesSamples(t *testing.T) {
	input := []float32{0.1, -0.2, 0.3}
	got := resampleLinear(input, 48000, 48000)
	if len(got) != len(input) {
		t.Fatalf("got %d samples, want %d", len(got), len(input))
	}
	got[0] = 1
	if input[0] == 1 {
		t.Fatal("resampling must return an independent slice")
	}
}

func TestEncodeFloat32ClampsAndSanitizesSamples(t *testing.T) {
	got, err := encodeFloat32([]float32{-2, -0.5, 0.5, 2, float32(math.NaN())}, 48000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	want := []float32{-1, -0.5, 0.5, 1, 0}
	if len(got) != len(want)*4 {
		t.Fatalf("encoded size = %d, want %d", len(got), len(want)*4)
	}
	for i, sample := range want {
		value := math.Float32frombits(binary.LittleEndian.Uint32(got[i*4:]))
		if value != sample {
			t.Fatalf("sample %d = %v, want %v", i, value, sample)
		}
	}
}

func TestEncodeRejectsEmptyAudio(t *testing.T) {
	if _, err := encodeFloat32(nil, 24000, 48000); err == nil {
		t.Fatal("expected empty audio error")
	}
}

func TestEncodeRejectsInvalidSampleRate(t *testing.T) {
	if _, err := encodeFloat32([]float32{0}, 0, 48000); err == nil {
		t.Fatal("expected invalid source sample rate error")
	}
	if _, err := encodeFloat32([]float32{0}, 24000, 0); err == nil {
		t.Fatal("expected invalid target sample rate error")
	}
}
