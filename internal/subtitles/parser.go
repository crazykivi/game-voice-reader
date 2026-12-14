package subtitles

import (
	"regexp"
	"strings"
	"unicode"
)

type Utterance struct {
	Character string
	Text      string
}

var (
	whitespacePattern = regexp.MustCompile(`\s+`)
	speakerPattern    = regexp.MustCompile(`^([\p{L}\p{N}\[\]()][\p{L}\p{N}\s\-'’\[\]()]{0,29}?)\s*[:;]\s*(.+)$`)
	ignoredLabels     = map[string]struct{}{
		"задание": {}, "миссия": {}, "цель": {}, "подсказка": {},
		"управление": {}, "внимание": {}, "ошибка": {}, "время": {},
		"счет": {}, "счёт": {}, "итог": {}, "награда": {}, "статус": {},
		"mission": {}, "objective": {}, "quest": {}, "task": {}, "level": {},
		"misión": {}, "objetivo": {}, "tarea": {}, "nivel": {},
		"mission objective": {}, "objetivo de misión": {},
	}
)

// Parse groups OCR lines into character utterances. Unlabelled lines only
// continue an utterance after a speaker has been identified.
func Parse(lines []string) []Utterance {
	var result []Utterance
	character := ""
	var parts []string

	flush := func() {
		if character != "" && len(parts) > 0 {
			result = append(result, Utterance{
				Character: character,
				Text:      strings.Join(parts, " "),
			})
		}
		character = ""
		parts = nil
	}

	for _, raw := range lines {
		line := strings.TrimSpace(whitespacePattern.ReplaceAllString(raw, " "))
		if len([]rune(line)) < 2 {
			continue
		}

		match := speakerPattern.FindStringSubmatch(line)
		if len(match) == 3 {
			name := strings.Trim(match[1], " []()")
			words := strings.Fields(name)
			if _, ignored := ignoredLabels[strings.ToLower(name)]; ignored || len(words) > 4 {
				flush()
				continue
			}

			flush()
			character = name
			parts = append(parts, strings.TrimSpace(match[2]))
			continue
		}

		if character != "" {
			parts = append(parts, line)
		}
	}

	flush()
	return result
}

// Normalize produces a language-neutral comparison key while preserving
// letters and digits from Cyrillic, Latin, and other Unicode scripts.
func Normalize(value string) string {
	var b strings.Builder
	space := false

	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if unicode.IsSpace(r) && b.Len() > 0 && !space {
			b.WriteByte(' ')
			space = true
		}
	}

	return strings.TrimSpace(b.String())
}
