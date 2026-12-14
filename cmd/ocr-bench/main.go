package main

import (
	"context"\n\t"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"time"

	"github.com/crazykivi/game-voice-reader/internal/ocr"
)

type report struct {
	Image      string   `json:"image"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Iterations int      `json:"iterations"`
	AverageMS  float64  `json:"average_ms"`
	MinMS      float64  `json:"min_ms"`
	MaxMS      float64  `json:"max_ms"`
	Text       []string `json:"text"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	inputPath := flag.String("input", "", "path to a PNG or JPEG screenshot")
	executable := flag.String("tesseract", "tesseract", "path to tesseract executable")
	tessdataDir := flag.String("tessdata-dir", "", "path to Tesseract tessdata directory")
	language := flag.String("language", "rus", "Tesseract language code")
	iterations := flag.Int("iterations", 3, "number of OCR runs")
	flag.Parse()

	if *inputPath == "" {
		return fmt.Errorf("-input is required")
	}
	if *iterations < 1 || *iterations > 100 {
		return fmt.Errorf("-iterations must be between 1 and 100")
	}

	file, err := os.Open(*inputPath)
	if err != nil {
		return fmt.Errorf("open input image: %w", err)
	}
	defer file.Close()

	source, _, err := image.Decode(file)
	if err != nil {
		return fmt.Errorf("decode input image: %w", err)
	}

	recognizer, err := ocr.New(ocr.Config{
		Executable:  *executable,
		TessdataDir: *tessdataDir,
		Language:    *language,
	})
	if err != nil {
		return err
	}

	var total time.Duration
	minimum := time.Duration(1<<63 - 1)
	var maximum time.Duration
	var recognized []string

	for i := 0; i < *iterations; i++ {
		start := time.Now()
		lines, err := recognizer.Recognize(context.Background(), source)
		elapsed := time.Since(start)
		if err != nil {
			return fmt.Errorf("OCR iteration %d: %w", i+1, err)
		}
		total += elapsed
		if elapsed < minimum {
			minimum = elapsed
		}
		if elapsed > maximum {
			maximum = elapsed
		}
		recognized = lines
	}

	bounds := source.Bounds()
	result := report{
		Image:      *inputPath,
		Width:      bounds.Dx(),
		Height:     bounds.Dy(),
		Iterations: *iterations,
		AverageMS:  float64(total.Microseconds()) / 1000 / float64(*iterations),
		MinMS:      float64(minimum.Microseconds()) / 1000,
		MaxMS:      float64(maximum.Microseconds()) / 1000,
		Text:       recognized,
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}
