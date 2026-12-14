package subtitles

import "strings"

const (
	defaultHistorySize = 25
	defaultThreshold   = 0.80
)

// Tracker confirms a subtitle only after it has appeared in consecutive
// observations, then suppresses recent duplicates per character.
type Tracker struct {
	pending      map[string]int
	history      []string
	historyLimit int
	threshold    float64
}

func NewTracker() *Tracker {
	return &Tracker{
		pending:      make(map[string]int),
		historyLimit: defaultHistorySize,
		threshold:    defaultThreshold,
	}
}

// Observe returns utterances confirmed in this frame. Pending candidates
// disappear when they are absent from the next observation.
func (t *Tracker) Observe(utterances []Utterance) []Utterance {
	current := make(map[string]struct{}, len(utterances))
	confirmed := make([]Utterance, 0, len(utterances))

	for _, utterance := range utterances {
		character := Normalize(utterance.Character)
		text := Normalize(utterance.Text)
		if len([]rune(text)) < 3 {
			continue
		}
		key := character + "\x00" + text
		if _, duplicateInFrame := current[key]; duplicateInFrame {
			continue
		}
		current[key] = struct{}{}

		if t.alreadySeen(key) {
			continue
		}

		t.pending[key]++
		if t.pending[key] >= 2 {
			confirmed = append(confirmed, utterance)
			t.remember(key)
			delete(t.pending, key)
		}
	}

	for key := range t.pending {
		if _, present := current[key]; !present {
			delete(t.pending, key)
		}
	}

	return confirmed
}

func (t *Tracker) alreadySeen(candidate string) bool {
	character, text, _ := strings.Cut(candidate, "\x00")
	for _, previous := range t.history {
		previousCharacter, previousText, _ := strings.Cut(previous, "\x00")
		if character != previousCharacter {
			continue
		}
		if text == previousText {
			return true
		}
		if abs(len([]rune(text))-len([]rune(previousText))) <= 5 &&
			(strings.Contains(text, previousText) || strings.Contains(previousText, text)) {
			return true
		}
		if similarity(text, previousText) >= t.threshold {
			return true
		}
	}
	return false
}

func (t *Tracker) remember(key string) {
	t.history = append(t.history, key)
	if len(t.history) > t.historyLimit {
		t.history = append([]string(nil), t.history[len(t.history)-t.historyLimit:]...)
	}
}

func similarity(a, b string) float64 {
	left, right := []rune(a), []rune(b)
	if len(left) == 0 && len(right) == 0 {
		return 1
	}

	previous := make([]int, len(right)+1)
	for j := range previous {
		previous[j] = j
	}

	for i, r := range left {
		current := make([]int, len(right)+1)
		current[0] = i + 1
		for j, other := range right {
			cost := 0
			if r != other {
				cost = 1
			}
			current[j+1] = min(
				current[j]+1,
				previous[j+1]+1,
				previous[j]+cost,
			)
		}
		previous = current
	}

	longest := max(len(left), len(right))
	return 1 - float64(previous[len(right)])/float64(longest)
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
