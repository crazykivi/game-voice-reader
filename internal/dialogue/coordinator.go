package dialogue

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/subtitles"
	"github.com/crazykivi/game-voice-reader/internal/tts"
)

var (
	ErrQueueFull = errors.New("dialogue queue is full")
	ErrClosed    = errors.New("dialogue coordinator is closed")
)

const (
	DefaultQueueSize             = 64
	DefaultMaxSimultaneousVoices = 2
	DefaultOverlapStartRatio     = 0.65
	DefaultMinStagger            = 550 * time.Millisecond
)

type Config struct {
	QueueSize             int
	MaxSimultaneousVoices int
	OverlapStartRatio     float64
	MinStagger            time.Duration
}

type Speaker interface {
	SynthesizeCharacter(name, text string) (tts.Audio, error)
}

type AudioOutput interface {
	Play(tts.Audio) error
}

type playbackTrack struct {
	character string
	startedAt time.Time
	duration  time.Duration
}

type Coordinator struct {
	speaker Speaker
	output  AudioOutput
	tracker *subtitles.Tracker
	jobs    chan []subtitles.Utterance
	errors  chan error
	done    chan struct{}

	maxVoices int
	overlap   float64
	stagger   time.Duration

	submitMu sync.Mutex
	closed   bool
}

func NewCoordinator(speaker Speaker, output AudioOutput, config Config) (*Coordinator, error) {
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
	if config.MaxSimultaneousVoices == 0 {
		config.MaxSimultaneousVoices = DefaultMaxSimultaneousVoices
	}
	if config.MaxSimultaneousVoices < 1 {
		return nil, errors.New("maximum simultaneous voices must be positive")
	}
	if config.OverlapStartRatio == 0 {
		config.OverlapStartRatio = DefaultOverlapStartRatio
	}
	if config.OverlapStartRatio <= 0 || config.OverlapStartRatio > 1 {
		return nil, errors.New("overlap start ratio must be greater than zero and at most one")
	}
	if config.MinStagger == 0 {
		config.MinStagger = DefaultMinStagger
	}
	if config.MinStagger < 0 {
		return nil, errors.New("minimum voice stagger must not be negative")
	}

	coordinator := &Coordinator{
		speaker:   speaker,
		output:    output,
		tracker:   subtitles.NewTracker(),
		jobs:      make(chan []subtitles.Utterance, config.QueueSize),
		errors:    make(chan error, config.QueueSize),
		done:      make(chan struct{}),
		maxVoices: config.MaxSimultaneousVoices,
		overlap:   config.OverlapStartRatio,
		stagger:   config.MinStagger,
	}
	go coordinator.run()
	return coordinator, nil
}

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

	var tracks []playbackTrack
	for batch := range c.jobs {
		for _, utterance := range batch {
			audio, err := c.speaker.SynthesizeCharacter(utterance.Character, utterance.Text)
			if err == nil {
				err = c.playWhenReady(utterance.Character, audio, &tracks)
			}
			if err != nil {
				select {
				case c.errors <- fmt.Errorf("speak %q: %w", utterance.Character, err):
				default:
				}
			}
		}
	}
}

func (c *Coordinator) playWhenReady(character string, audio tts.Audio, tracks *[]playbackTrack) error {
	if audio.SampleRate <= 0 || len(audio.Samples) == 0 {
		return errors.New("synthesized audio is empty or has an invalid sample rate")
	}
	duration := time.Duration(float64(len(audio.Samples)) / float64(audio.SampleRate) * float64(time.Second))
	if duration <= 0 {
		return errors.New("synthesized audio has no playback duration")
	}

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		now := time.Now()
		active := (*tracks)[:0]
		for _, track := range *tracks {
			if now.Sub(track.startedAt) < track.duration {
				active = append(active, track)
			}
		}
		*tracks = active

		canStart := len(active) == 0
		if len(active) > 0 && len(active) < c.maxVoices {
			canStart = true
			for _, track := range active {
				if track.character == character {
					canStart = false
					break
				}
			}
			if canStart {
				first := active[0]
				elapsed := now.Sub(first.startedAt)
				progress := float64(elapsed) / float64(first.duration)
				canStart = elapsed >= c.stagger && progress >= c.overlap
			}
		}

		if canStart {
			if err := c.output.Play(audio); err != nil {
				return err
			}
			*tracks = append(*tracks, playbackTrack{
				character: character,
				startedAt: time.Now(),
				duration:  duration,
			})
			return nil
		}

		<-ticker.C
	}
}
