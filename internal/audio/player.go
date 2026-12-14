package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
	"github.com/crazykivi/game-voice-reader/internal/tts"
)

const DefaultSampleRate = 48000

type Config struct {
	SampleRate int
	BufferSize time.Duration
}

type Player struct {
	context *oto.Context

	mu     sync.Mutex
	active map[*oto.Player]struct{}
	closed bool

	stop chan struct{}
	done chan struct{}
}

func NewPlayer(config Config) (*Player, error) {
	if config.SampleRate == 0 {
		config.SampleRate = DefaultSampleRate
	}
	if config.SampleRate < 8000 || config.SampleRate > 192000 {
		return nil, errors.New("output sample rate must be between 8000 and 192000 Hz")
	}
	if config.BufferSize == 0 {
		config.BufferSize = 80 * time.Millisecond
	}
	if config.BufferSize < 0 {
		return nil, errors.New("audio buffer size must not be negative")
	}

	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:    config.SampleRate,
		ChannelCount:  1,
		Format:        oto.FormatFloat32LE,
		BufferSize:    config.BufferSize,
		ApplicationName: "Game Voice Reader",
	})
	if err != nil {
		return nil, fmt.Errorf("initialize audio output: %w", err)
	}

	<-ready
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("audio output is unavailable: %w", err)
	}

	p := &Player{
		context: ctx,
		active:  make(map[*oto.Player]struct{}),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go p.cleanupLoop()
	return p, nil
}

func (p *Player) Play(audio tts.Audio) error {
	if p == nil {
		return errors.New("audio player is not initialized")
	}
	if audio.SampleRate <= 0 {
		return errors.New("audio sample rate must be positive")
	}
	data, err := encodeFloat32(audio.Samples, audio.SampleRate, p.sampleRate())
	if err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("audio player is closed")
	}
	if err := p.context.Err(); err != nil {
		return fmt.Errorf("audio output failed: %w", err)
	}

	source := bytes.NewReader(data)
	player := p.context.NewPlayer(source)
	p.active[player] = struct{}{}
	player.Play()
	return nil
}

func (p *Player) StopAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for player := range p.active {
		player.PauseAndStopReading()
		delete(p.active, player)
	}
}

func (p *Player) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.stop)
	for player := range p.active {
		player.PauseAndStopReading()
		delete(p.active, player)
	}
	p.mu.Unlock()

	<-p.done
	_ = p.context.Suspend()
}

func (p *Player) sampleRate() int {
	return DefaultSampleRate
}

func (p *Player) cleanupLoop() {
	defer close(p.done)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.mu.Lock()
			for player := range p.active {
				if player.Err() != nil || (!player.IsPlaying() && player.BufferedSize() == 0) {
					player.PauseAndStopReading()
					delete(p.active, player)
				}
			}
			p.mu.Unlock()
		}
	}
}

func encodeFloat32(samples []float32, sourceRate, targetRate int) ([]byte, error) {
	if len(samples) == 0 {
		return nil, errors.New("audio samples are empty")
	}
	if sourceRate <= 0 || targetRate <= 0 {
		return nil, errors.New("sample rates must be positive")
	}

	resampled := resampleLinear(samples, sourceRate, targetRate)
	data := make([]byte, len(resampled)*4)
	for i, sample := range resampled {
		if math.IsNaN(float64(sample)) || math.IsInf(float64(sample), 0) {
			sample = 0
		}
		if sample > 1 {
			sample = 1
		} else if sample < -1 {
			sample = -1
		}
		binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(sample))
	}
	return data, nil
}

func resampleLinear(samples []float32, sourceRate, targetRate int) []float32 {
	if sourceRate == targetRate || len(samples) < 2 {
		return append([]float32(nil), samples...)
	}

	outputLength := int(math.Round(float64(len(samples)-1)*float64(targetRate)/float64(sourceRate))) + 1
	output := make([]float32, outputLength)
	ratio := float64(sourceRate) / float64(targetRate)

	for i := range output {
		position := float64(i) * ratio
		left := int(position)
		if left >= len(samples)-1 {
			output[i] = samples[len(samples)-1]
			continue
		}
		fraction := float32(position - float64(left))
		output[i] = samples[left] + (samples[left+1]-samples[left])*fraction
	}
	return output
}
