# Game Voice Reader — Python runtime prototype

This folder restores the previously working local Python pipeline as an isolated prototype. It does not delete or replace the Go application yet.

- Russian OCR via Windows OCR (winocr), without starting Tesseract for every frame.
- Silero Russian TTS v5_6_ru, with local model directory support.
- One persistent sounddevice output stream mixes up to two voices.
- F10 pauses and clears current playback and queued jobs. F11 reselects the capture rectangle without restarting.
- voices.json stores per-character speaker, pitch and rate assignments beside the app. Startup offers voice selection and audition for Jason and Lucia.
- The subtitle parser accepts explicit speaker labels, preserves colons in dialogue and does not append unlabelled action/objective rows to a previous character.

## Development setup (Git Bash / MSYS2 UCRT64)

Install a matching PyTorch Windows wheel separately from pytorch.org/get-started/locally/ (CPU is the smaller baseline; CUDA only if supported). Then run:

    python -m pip install -r python_engine/requirements.txt
    PYTHONPATH=python_engine python -m pytest python_engine/tests -q
    PYTHONPATH=python_engine python -m gvr.main

For portable packaging, place the complete Silero hub repository/model under models/silero and bundle the Python runtime and dependencies beside the launcher. This prototype does not yet claim a compact standalone executable. Offline packaging and PyTorch footprint reduction require separate clean-machine validation.
