# Portable runtime paths

The Windows application resolves all runtime resources relative to its own executable:

- `settings.json` — capture region and capture interval.
- `voices.json` — protagonist and NPC voice assignments.
- `ocr/tesseract.exe` and `ocr/tessdata/` — local Russian OCR.
- `models/tts/sherpa-onnx-supertonic-3-tts-int8-2026-05-11/` — local TTS model.

`internal/app.PathsFromExecutable` is pure path resolution and is covered by tests. The Windows runtime uses `voices.Load(paths.Voices)`; it must not call `voices.LoadDefault()` or `voices.ConfigPath()`, because those resolve to a user-level system configuration directory.

The runtime factory initializes TTS, audio, OCR, dialogue coordination, capture pipeline, and the start/pause controller. It does not download dependencies. Missing local resources cause startup to fail with a descriptive error.

This is the runtime contract for the portable package planned in PR #21. The final packaging step will supply the Tesseract binary, Russian traineddata, TTS model and native DLLs beside the EXE.
