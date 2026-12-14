package subtitles

import (
	"reflect"
	"testing"
)

func TestParseSpeakerAndContinuation(t *testing.T) {
	got := Parse([]string{
		"Люсия: Привет!",
		"Как твои дела?",
		"Джейсон: Всё хорошо.",
	})

	want := []Utterance{
		{Character: "Люсия", Text: "Привет! Как твои дела?"},
		{Character: "Джейсон", Text: "Всё хорошо."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse() = %#v, want %#v", got, want)
	}
}

func TestParseLatinSpeakerAndIgnoredLabel(t *testing.T) {
	got := Parse([]string{
		"MISSION: Find the exit",
		"Jason: We should leave.",
		"Now.",
	})
	want := []Utterance{
		{Character: "Jason", Text: "We should leave. Now."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse() = %#v, want %#v", got, want)
	}
}

func TestParseDoesNotReadUnlabelledText(t *testing.T) {
	if got := Parse([]string{"Press E to interact", "You found a key"}); len(got) != 0 {
		t.Fatalf("Parse() = %#v, want no utterances", got)
	}
}

func TestParseRejectsLongSpeakerLabels(t *testing.T) {
	got := Parse([]string{
		"Very long system notification label: This is not dialogue",
		"Guard: Stop right there!",
	})
	want := []Utterance{{Character: "Guard", Text: "Stop right there!"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse() = %#v, want %#v", got, want)
	}
}

func TestNormalizeSupportsRussianAndSpanish(t *testing.T) {
	got := Normalize("¡¿Qué pasó, Люсия?!")
	if got != "qué pasó люсия" {
		t.Fatalf("Normalize() = %q", got)
	}
}

func TestTrackerRequiresTwoConsecutiveObservations(t *testing.T) {
	tracker := NewTracker()
	line := []Utterance{{Character: "Lucia", Text: "Hello there!"}}

	if got := tracker.Observe(line); len(got) != 0 {
		t.Fatalf("first observation confirmed %#v", got)
	}
	if got := tracker.Observe(line); !reflect.DeepEqual(got, line) {
		t.Fatalf("second observation = %#v, want %#v", got, line)
	}
	if got := tracker.Observe(line); len(got) != 0 {
		t.Fatalf("already spoken line confirmed again: %#v", got)
	}
}

func TestTrackerDropsMissingPendingLine(t *testing.T) {
	tracker := NewTracker()
	tracker.Observe([]Utterance{{Character: "Lucia", Text: "First line"}})
	tracker.Observe([]Utterance{{Character: "Jason", Text: "Different line"}})

	got := tracker.Observe([]Utterance{{Character: "Lucia", Text: "First line"}})
	if len(got) != 0 {
		t.Fatalf("line confirmed without consecutive observations: %#v", got)
	}
}

func TestTrackerCountsDuplicateTextOnlyOncePerFrame(t *testing.T) {
	tracker := NewTracker()
	line := Utterance{Character: "Lucia", Text: "Same line appears twice"}

	if got := tracker.Observe([]Utterance{line, line}); len(got) != 0 {
		t.Fatalf("one frame confirmed duplicate text: %#v", got)
	}
	if got := tracker.Observe([]Utterance{line}); len(got) != 1 {
		t.Fatalf("second frame should confirm one utterance, got %#v", got)
	}
}
