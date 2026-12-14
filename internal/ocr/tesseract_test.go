package ocr

import (
	"context"
	"errors"
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	languages string
	output    string
	err       error
	args      []string
	input     []byte
}

func (f *fakeRunner) Run(_ context.Context, _ string, args []string, input []byte) ([]byte, error) {
	f.args = append([]string(nil), args...)
	f.input = append([]byte(nil), input...)
	if strings.Contains(strings.Join(args, " "), "--list-langs") {
		return []byte(f.languages), nil
	}
	return []byte(f.output), f.err
}

func TestNewRequiresRussianLanguage(t *testing.T) {
	runner := &fakeRunner{languages: "List of available languages (1):\neng\n"}
	_, err := newRecognizer(Config{}, runner)
	if !errors.Is(err, ErrLanguageUnavailable) {
		t.Fatalf("expected missing Russian language error, got %v", err)
	}
}

func TestRecognizeReturnsTrimmedLines(t *testing.T) {
	runner := &fakeRunner{
		languages: "List of available languages (2):\neng\nrus\n",
		output:    "  Джейсон: Привет.  \r\n\r\nЛюсия: Как дела?  \n",
	}
	recognizer, err := newRecognizer(Config{}, runner)
	if err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.White)
		}
	}

	lines, err := recognizer.Recognize(context.Background(), img)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Джейсон: Привет.", "Люсия: Как дела?"}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("Recognize() = %#v, want %#v", lines, want)
	}
	if len(runner.input) == 0 || string(runner.input[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatal("Tesseract input is not a PNG image")
	}
	if !strings.Contains(strings.Join(runner.args, " "), "--psm 6") {
		t.Fatalf("unexpected Tesseract arguments: %v", runner.args)
	}
}

func TestRecognizeRejectsInvalidImages(t *testing.T) {
	runner := &fakeRunner{languages: "rus\n"}
	recognizer, err := newRecognizer(Config{}, runner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recognizer.Recognize(context.Background(), nil); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected invalid image error, got %v", err)
	}
	large := image.NewRGBA(image.Rect(0, 0, 4097, 4097))
	if _, err := recognizer.Recognize(context.Background(), large); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected oversized image error, got %v", err)
	}
}

func TestNewValidatesConfiguration(t *testing.T) {
	runner := &fakeRunner{languages: "rus\n"}
	_, err := newRecognizer(Config{PageSegMode: 14}, runner)
	if err == nil {
		t.Fatal("expected invalid page segmentation mode error")
	}
	_, err = newRecognizer(Config{Timeout: -time.Second}, runner)
	if err == nil {
		t.Fatal("expected invalid timeout error")
	}
}

func TestRecognizePropagatesEngineErrors(t *testing.T) {
	runner := &fakeRunner{languages: "rus\n", err: errors.New("engine failed")}
	recognizer, err := newRecognizer(Config{}, runner)
	if err != nil {
		t.Fatal(err)
	}
	runner.err = errors.New("recognition failed")
	_, err = recognizer.Recognize(context.Background(), image.NewRGBA(image.Rect(0, 0, 8, 8)))
	if err == nil || !strings.Contains(err.Error(), "recognition failed") {
		t.Fatalf("expected recognition error, got %v", err)
	}
}
