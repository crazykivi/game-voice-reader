//go:build windows && amd64 && cgo

package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

//go:embed testdata/ru.txt
var defaultCorpus string

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type memorySnapshot struct {
	WorkingSetBytes     uint64 `json:"working_set_bytes"`
	PeakWorkingSetBytes uint64 `json:"peak_working_set_bytes"`
}

type sampleResult struct {
	Text              string    `json:"text"`
	FirstSynthesisMS  float64   `json:"first_synthesis_ms"`
	FirstAudioSeconds float64   `json:"first_audio_seconds"`
	FirstRTF          float64   `json:"first_rtf"`
	WarmSynthesisMS   []float64 `json:"warm_synthesis_ms,omitempty"`
	WarmAverageRTF    float64   `json:"warm_average_rtf,omitempty"`
	AudioFiles        []string  `json:"audio_files"`
}

type voiceAuditionSample struct {
	Text          string  `json:"text"`
	SynthesisMS   float64 `json:"synthesis_ms"`
	AudioSeconds  float64 `json:"audio_seconds"`
	RTF           float64 `json:"rtf"`
	AudioFile     string  `json:"audio_file"`
}

type voiceAuditionSpeaker struct {
	SpeakerID int                   `json:"speaker_id"`
	Samples   []voiceAuditionSample `json:"samples"`
}

type voiceAuditionReport struct {
	GeneratedAt string                `json:"generated_at"`
	Model       string                `json:"model"`
	Language    string                `json:"language"`
	Threads     int                   `json:"threads"`
	NumSteps    int                   `json:"num_steps"`
	Speakers    []voiceAuditionSpeaker `json:"speakers"`
}

type benchmarkReport struct {
	GeneratedAt         string         `json:"generated_at"`
	Model               string         `json:"model"`
	Language            string         `json:"language"`
	SpeakerID           int            `json:"speaker_id"`
	NumSteps            int            `json:"num_steps"`
	Threads             int            `json:"threads"`
	Iterations          int            `json:"iterations"`
	LoadTimeMS          float64        `json:"load_time_ms"`
	MemoryAfterLoad     memorySnapshot `json:"memory_after_load"`
	PeakWorkingSetBytes uint64         `json:"peak_working_set_bytes"`
	Samples             []sampleResult `json:"samples"`
}

func main() {
	modelDir := flag.String("model-dir", "", "каталог распакованной модели Supertonic 3")
	outputDir := flag.String("output-dir", "tts-bench-output", "каталог WAV и results.json")
	corpusPath := flag.String("corpus", "", "необязательный UTF-8 файл: одна фраза на строку")
	iterations := flag.Int("iterations", 3, "число генераций каждой фразы, включая первый запуск")
	threads := flag.Int("threads", 1, "число потоков sherpa-onnx")
	speakerID := flag.Int("speaker-id", 0, "ID голоса Supertonic (0–9)")
	numSteps := flag.Int("steps", 8, "число шагов генерации Supertonic")
	voiceAudition := flag.Bool("voice-audition", false, "сгенерировать сравнительные WAV для всех 10 голосов")
	flag.Parse()

	if err := run(*modelDir, *outputDir, *corpusPath, *iterations, *threads, *speakerID, *numSteps, *voiceAudition); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

func run(modelDir, outputDir, corpusPath string, iterations, threads, speakerID, numSteps int, voiceAudition bool) error {
	if modelDir == "" {
		return errors.New("укажи -model-dir")
	}
	if iterations < 1 {
		return errors.New("-iterations должен быть не меньше 1")
	}
	if threads < 1 {
		return errors.New("-threads должен быть не меньше 1")
	}
	if speakerID < 0 || speakerID > 9 {
		return errors.New("-speaker-id должен быть в диапазоне 0–9")
	}
	if numSteps < 1 {
		return errors.New("-steps должен быть не меньше 1")
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("создать каталог результатов: %w", err)
	}

	files := map[string]string{
		"duration_predictor": "duration_predictor.int8.onnx",
		"text_encoder":       "text_encoder.int8.onnx",
		"vector_estimator":   "vector_estimator.int8.onnx",
		"vocoder":            "vocoder.int8.onnx",
		"tts_json":           "tts.json",
		"unicode_indexer":    "unicode_indexer.bin",
		"voice_style":        "voice.bin",
	}
	paths := make(map[string]string, len(files))
	for key, filename := range files {
		path := filepath.Join(modelDir, filename)
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("не найден файл модели %q: %w", path, err)
		}
		paths[key] = path
	}

	corpus, err := loadCorpus(corpusPath)
	if err != nil {
		return err
	}
	if len(corpus) == 0 {
		return errors.New("тестовый корпус пуст")
	}

	config := sherpa.OfflineTtsConfig{
		Model: sherpa.OfflineTtsModelConfig{
			Supertonic: sherpa.OfflineTtsSupertonicModelConfig{
				DurationPredictor: paths["duration_predictor"],
				TextEncoder:       paths["text_encoder"],
				VectorEstimator:   paths["vector_estimator"],
				Vocoder:           paths["vocoder"],
				TtsJson:           paths["tts_json"],
				UnicodeIndexer:    paths["unicode_indexer"],
				VoiceStyle:        paths["voice_style"],
			},
			NumThreads: threads,
			Provider:   "cpu",
			Debug:      0,
		},
		MaxNumSentences: 1,
	}

	fmt.Printf("Загрузка Supertonic 3: %s\n", modelDir)
	loadStarted := time.Now()
	tts := sherpa.NewOfflineTts(&config)
	loadTime := time.Since(loadStarted)
	if tts == nil {
		return errors.New("sherpa-onnx не смог загрузить модель")
	}
	defer sherpa.DeleteOfflineTts(tts)

	if voiceAudition {
		return runVoiceAudition(tts, corpus, outputDir, threads, numSteps)
	}

	afterLoad := readProcessMemory()
	report := benchmarkReport{
		GeneratedAt:         time.Now().Format(time.RFC3339),
		Model:               "supertonic-3-tts-int8",
		Language:            "ru",
		SpeakerID:           speakerID,
		NumSteps:            numSteps,
		Threads:             threads,
		Iterations:          iterations,
		LoadTimeMS:          float64(loadTime.Microseconds()) / 1000,
		MemoryAfterLoad:     afterLoad,
		PeakWorkingSetBytes: afterLoad.PeakWorkingSetBytes,
		Samples:             make([]sampleResult, 0, len(corpus)),
	}

	fmt.Printf("Модель загружена за %.1f мс; RAM процесса: %.1f MiB\n",
		report.LoadTimeMS, float64(afterLoad.WorkingSetBytes)/(1024*1024))

	for sampleIndex, text := range corpus {
		result := sampleResult{
			Text:            text,
			WarmSynthesisMS: make([]float64, 0, iterations-1),
			AudioFiles:      make([]string, 0, iterations),
		}
		var warmRTFSum float64

		for iteration := 0; iteration < iterations; iteration++ {
			generationConfig := sherpa.GenerationConfig{
				Sid:          speakerID,
				NumSteps:     numSteps,
				Speed:        1.0,
				SilenceScale: 0.2,
				Extra:        json.RawMessage(`{"lang":"ru"}`),
			}

			started := time.Now()
			audio := tts.GenerateWithConfig(text, &generationConfig, nil)
			elapsed := time.Since(started)
			if audio == nil || len(audio.Samples) == 0 || audio.SampleRate <= 0 {
				return fmt.Errorf("пустой результат синтеза для фразы %d, запуск %d", sampleIndex+1, iteration+1)
			}

			duration := float64(len(audio.Samples)) / float64(audio.SampleRate)
			elapsedMS := float64(elapsed.Microseconds()) / 1000
			rtf := elapsed.Seconds() / duration

			filename := fmt.Sprintf("phrase-%02d-run-%02d.wav", sampleIndex+1, iteration+1)
			audioPath := filepath.Join(outputDir, filename)
			if !audio.Save(audioPath) {
				return fmt.Errorf("не удалось сохранить WAV: %s", audioPath)
			}
			result.AudioFiles = append(result.AudioFiles, filename)

			if iteration == 0 {
				result.FirstSynthesisMS = elapsedMS
				result.FirstAudioSeconds = duration
				result.FirstRTF = rtf
			} else {
				result.WarmSynthesisMS = append(result.WarmSynthesisMS, elapsedMS)
				warmRTFSum += rtf
			}

			mem := readProcessMemory()
			if mem.PeakWorkingSetBytes > report.PeakWorkingSetBytes {
				report.PeakWorkingSetBytes = mem.PeakWorkingSetBytes
			}

			fmt.Printf("[%d/%d] запуск %d/%d: %.1f мс, аудио %.2f с, RTF %.3f\n",
				sampleIndex+1, len(corpus), iteration+1, iterations, elapsedMS, duration, rtf)
		}

		if len(result.WarmSynthesisMS) > 0 {
			result.WarmAverageRTF = warmRTFSum / float64(len(result.WarmSynthesisMS))
		}
		report.Samples = append(report.Samples, result)
	}

	reportPath := filepath.Join(outputDir, "results.json")
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("сформировать JSON-отчёт: %w", err)
	}
	if err := os.WriteFile(reportPath, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("сохранить JSON-отчёт: %w", err)
	}

	fmt.Printf("\nГотово. Отчёт: %s\n", reportPath)
	fmt.Printf("Пиковый working set: %.1f MiB\n", float64(report.PeakWorkingSetBytes)/(1024*1024))
	return nil
}


func runVoiceAudition(tts *sherpa.OfflineTts, corpus []string, outputDir string, threads, numSteps int) error {
	report := voiceAuditionReport{
		GeneratedAt: time.Now().Format(time.RFC3339),
		Model:       "supertonic-3-tts-int8",
		Language:    "ru",
		Threads:     threads,
		NumSteps:    numSteps,
		Speakers:    make([]voiceAuditionSpeaker, 0, 10),
	}

	for speakerID := 0; speakerID < 10; speakerID++ {
		speaker := voiceAuditionSpeaker{
			SpeakerID: speakerID,
			Samples:   make([]voiceAuditionSample, 0, len(corpus)),
		}
		fmt.Printf("\\nГолос %d/9\\n", speakerID)
		for phraseIndex, text := range corpus {
			config := sherpa.GenerationConfig{
				Sid:          speakerID,
				NumSteps:     numSteps,
				Speed:        1.0,
				SilenceScale: 0.2,
				Extra:        json.RawMessage(`{"lang":"ru"}`),
			}
			started := time.Now()
			audio := tts.GenerateWithConfig(text, &config, nil)
			elapsed := time.Since(started)
			if audio == nil || len(audio.Samples) == 0 || audio.SampleRate <= 0 {
				return fmt.Errorf("пустой результат синтеза: голос %d, фраза %d", speakerID, phraseIndex+1)
			}

			duration := float64(len(audio.Samples)) / float64(audio.SampleRate)
			filename := fmt.Sprintf("speaker-%02d-phrase-%02d.wav", speakerID, phraseIndex+1)
			audioPath := filepath.Join(outputDir, filename)
			if !audio.Save(audioPath) {
				return fmt.Errorf("не удалось сохранить WAV: %s", audioPath)
			}
			elapsedMS := float64(elapsed.Microseconds()) / 1000
			speaker.Samples = append(speaker.Samples, voiceAuditionSample{
				Text:         text,
				SynthesisMS:  elapsedMS,
				AudioSeconds: duration,
				RTF:          elapsed.Seconds() / duration,
				AudioFile:    filename,
			})
			fmt.Printf("  [%d/%d] %.1f мс, аудио %.2f с\\n", phraseIndex+1, len(corpus), elapsedMS, duration)
		}
		report.Speakers = append(report.Speakers, speaker)
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("сформировать отчёт прослушивания: %w", err)
	}
	reportPath := filepath.Join(outputDir, "voice-audition.json")
	if err := os.WriteFile(reportPath, append(data, '\\n'), 0o644); err != nil {
		return fmt.Errorf("сохранить отчёт прослушивания: %w", err)
	}
	fmt.Printf("\\nГотово. 10 голосов, %d фраз на каждый. Отчёт: %s\\n", len(corpus), reportPath)
	return nil
}

func loadCorpus(path string) ([]string, error) {
	content := defaultCorpus
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("прочитать корпус: %w", err)
		}
		content = string(data)
	}

	var phrases []string
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			phrases = append(phrases, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("прочитать строки корпуса: %w", err)
	}
	return phrases, nil
}

func readProcessMemory() memorySnapshot {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return memorySnapshot{}
	}

	var counters processMemoryCounters
	counters.CB = uint32(unsafe.Sizeof(counters))
	proc := syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	ok, _, _ := proc.Call(
		uintptr(process),
		uintptr(unsafe.Pointer(&counters)),
		uintptr(counters.CB),
	)
	if ok == 0 {
		return memorySnapshot{}
	}
	return memorySnapshot{
		WorkingSetBytes:     uint64(counters.WorkingSetSize),
		PeakWorkingSetBytes: uint64(counters.PeakWorkingSetSize),
	}
}
