package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	defaultLanguage = "rus"
	defaultPSM      = 6
	defaultTimeout  = 3 * time.Second
	maxImagePixels  = 16_777_216
)

var (
	ErrLanguageUnavailable = errors.New("required OCR language is unavailable")
	ErrInvalidImage        = errors.New("OCR image is empty or too large")
)

type Config struct {
	Executable  string
	TessdataDir string
	Language    string
	PageSegMode int
	Timeout     time.Duration
}

type Recognizer struct {
	config Config
	runner commandRunner
}

type commandRunner interface {
	Run(ctx context.Context, executable string, args []string, input []byte) ([]byte, error)
}

type execRunner struct{}

func New(config Config) (*Recognizer, error) {
	return newRecognizer(config, execRunner{})
}

func newRecognizer(config Config, runner commandRunner) (*Recognizer, error) {
	if runner == nil {
		return nil, errors.New("OCR command runner is required")
	}
	config.Executable = strings.TrimSpace(config.Executable)
	if config.Executable == "" {
		config.Executable = "tesseract"
	}
	if config.Language == "" {
		config.Language = defaultLanguage
	}
	if config.PageSegMode == 0 {
		config.PageSegMode = defaultPSM
	}
	if config.PageSegMode < 0 || config.PageSegMode > 13 {
		return nil, errors.New("Tesseract page segmentation mode must be between 0 and 13")
	}
	if config.Timeout == 0 {
		config.Timeout = defaultTimeout
	}
	if config.Timeout < 0 {
		return nil, errors.New("OCR timeout must be positive")
	}
	if config.TessdataDir != "" {
		config.TessdataDir = strings.TrimSpace(config.TessdataDir)
	}

	if _, ok := runner.(execRunner); ok {
		path, err := exec.LookPath(config.Executable)
		if err != nil {
			return nil, fmt.Errorf("find Tesseract executable: %w", err)
		}
		config.Executable = path
	}

	recognizer := &Recognizer{config: config, runner: runner}
	ctx, cancel := context.WithTimeout(context.Background(), config.Timeout)
	defer cancel()

	output, err := runner.Run(ctx, config.Executable, recognizer.baseArgs([]string{"--list-langs"}), nil)
	if err != nil {
		return nil, fmt.Errorf("check Tesseract languages: %w", err)
	}
	if !containsLanguage(string(output), config.Language) {
		return nil, fmt.Errorf("%w: %s", ErrLanguageUnavailable, config.Language)
	}

	return recognizer, nil
}

func (r *Recognizer) Recognize(ctx context.Context, source image.Image) ([]string, error) {
	if source == nil {
		return nil, ErrInvalidImage
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxImagePixels {
		return nil, ErrInvalidImage
	}

	var input bytes.Buffer
	if err := png.Encode(&input, source); err != nil {
		return nil, fmt.Errorf("encode OCR image: %w", err)
	}

	if ctx == nil {
		return nil, errors.New("OCR context is required")
	}
	ctx, cancel := context.WithTimeout(ctx, r.config.Timeout)
	defer cancel()

	args := r.baseArgs([]string{"stdin", "stdout", "-l", r.config.Language, "--oem", "1", "--psm", strconv.Itoa(r.config.PageSegMode), "-c", "preserve_interword_spaces=1"})
	output, err := r.runner.Run(ctx, r.config.Executable, args, input.Bytes())
	if err != nil {
		return nil, fmt.Errorf("recognize image with Tesseract: %w", err)
	}

	text := strings.TrimSpace(strings.ReplaceAll(string(output), "\r", ""))
	if text == "" {
		return nil, nil
	}

	rawLines := strings.Split(text, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func (r *Recognizer) baseArgs(args []string) []string {
	result := make([]string, 0, len(args)+2)
	if r.config.TessdataDir != "" {
		result = append(result, "--tessdata-dir", r.config.TessdataDir)
	}
	return append(result, args...)
}

func containsLanguage(output, language string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == language {
			return true
		}
	}
	return false
}

func (execRunner) Run(ctx context.Context, executable string, args []string, input []byte) ([]byte, error) {
	command := exec.CommandContext(ctx, executable, args...)
	command.Stdin = bytes.NewReader(input)

	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("%w: %s", err, detail)
		}
		return nil, err
	}
	return output, nil
}
