package dialogue

import (
	"errors"
	"fmt"
	"sync"

	"github.com/crazykivi/game-voice-reader/internal/subtitles"
	"github.com/crazykivi/game-voice-reader/internal/voice"
)

var (
	ErrQueueFull = errors.New("dialogue queue is full")
	ErrClosed    = errors.New("dialogue coordinator is closed")
)

const DefaultQueueSize = 64

type Config struct {
	QueueSize int
}

type Speaker interface {
	SpeakCharacter(name, text string, output voice.AudioOutput) error
}

type Coordinator struct {
	speaker Speaker
	output  voice.AudioOutput
	tracker *subtitles.Tracker
	jobs    chan []subtitles.Utterance
	errors  chan error
	done    chan struct{}

	submitMu sync.Mutex
	closed   bool
}

func NewCoordinator(speaker Speaker, output voice.AudioOutput, config Config) (*Coordinator, error) {
	if speaker == nil {
		return nil, errors.New("voice runtime is required")
	}
	if output == nil {
		return nil, errors.New("audio output is required")
	}
	if config.QueueSize == 0 {
		config.QueueSize = DefaultQueueSize
	}
	if config.QueueSize < 1 {
		return nil, errors.New("dialogue queue size must be positive")
	}

	coordinator := &Coordinator{
		speaker: speaker,
		output:  output,
		tracker: subtitles.NewTracker(),
		jobs:    make(chan []subtitles.Utterance, config.QueueSize),
		errors:  make(chan error, config.QueueSize),
		done:    make(chan struct{}),
	}
	go coordinator.run()
	return coordinator, nil
}

// SubmitFrame parses one OCR observation and queues newly confirmed utterances.
// It never waits for TTS synthesis or audio playback.
func (c *Coordinator) SubmitFrame(lines []string) (int, error) {
	if c == nil {
		return 0, errors.New("dialogue coordinator is not initialized")
	}

	parsed := subtitles.Parse(lines)

	c.submitMu.Lock()
	defer c.submitMu.Unlock()

	if c.closed {
		return 0, ErrClosed
	}
	if len(c.jobs) == cap(c.jobs) {
		return 0, ErrQueueFull
	}

	confirmed := c.tracker.Observe(parsed)
	if len(confirmed) == 0 {
		return 0, nil
	}

	c.jobs <- confirmed
	return len(confirmed), nil
}

func (c *Coordinator) Errors() <-chan error {
	if c == nil {
		return nil
	}
	return c.errors
}

// Close stops accepting frames, drains already queued utterances, and waits
// for the synthesis worker to finish.
func (c *Coordinator) Close() {
	if c == nil {
		return
	}

	c.submitMu.Lock()
	if !c.closed {
		c.closed = true
		close(c.jobs)
	}
	c.submitMu.Unlock()

	<-c.done
}

func (c *Coordinator) run() {
	defer close(c.done)
	defer close(c.errors)

	for batch := range c.jobs {
		for _, utterance := range batch {
			if err := c.speaker.SpeakCharacter(utterance.Character, utterance.Text, c.output); err != nil {
				select {
				case c.errors <- fmt.Errorf("speak %q: %w", utterance.Character, err):
				default:
				}
			}
		}
	}
}
