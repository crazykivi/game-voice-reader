package subtitles

import "testing"

func TestTrackerConfirmsSameTextForDifferentCharacters(t *testing.T) {
	tracker := NewTracker()
	jason := Utterance{Character: "Jason", Text: "Я уже здесь."}
	lucia := Utterance{Character: "Lucia", Text: "Я уже здесь."}

	if got := tracker.Observe([]Utterance{jason, lucia}); len(got) != 0 {
		t.Fatalf("first observation confirmed %d utterances, want 0", len(got))
	}

	got := tracker.Observe([]Utterance{jason, lucia})
	if len(got) != 2 {
		t.Fatalf("second observation confirmed %d utterances, want 2", len(got))
	}
	if got[0].Character != "Jason" || got[1].Character != "Lucia" {
		t.Fatalf("unexpected character order: %#v", got)
	}
}

func TestTrackerSuppressesRepeatPerCharacter(t *testing.T) {
	tracker := NewTracker()
	first := Utterance{Character: "Jason", Text: "Это повторная реплика."}
	tracker.Observe([]Utterance{first})
	if got := tracker.Observe([]Utterance{first}); len(got) != 1 {
		t.Fatalf("initial confirmation count = %d, want 1", len(got))
	}
	for i := 0; i < 3; i++ {
		if got := tracker.Observe([]Utterance{first}); len(got) != 0 {
			t.Fatalf("repeat observation %d produced %d utterances", i, len(got))
		}
	}
}
