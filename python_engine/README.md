# Game Voice Reader — Python runtime

This directory contains the local Python runtime restored from the original working prototype.

- Russian OCR through Windows OCR (winocr).
- Russian Silero v5_6_ru TTS with local model assets.
- One persistent sounddevice stream mixes up to two voices.
- F10 pauses and clears playback and queued jobs; F11 reselects the capture rectangle.
- Per-character voice assignments are stored in `voices.json` beside the executable.

## Portable Windows build

The `Portable Windows package` workflow (job `Build portable Python x64`) builds a Windows x64 **directory-based** distribution. It includes the Python runtime, CPU PyTorch, native dependencies, OCR integration, Silero source files and the Russian model checkpoint. The build runs a smoke test that imports the packaged dependencies, loads the local model and synthesizes a short Russian phrase.

The resulting archive is published as the GitHub Actions artifact `GameVoiceReader-portable-windows-x64`. Extract the archive and launch `GameVoiceReader.exe`. Keep the complete folder together; do not move the executable out of it.

The runtime does not download the model. The model is fetched only during CI packaging and is placed under `models/silero` before the archive is created. Configuration files are written beside the executable.

This is an **onedir** package, not a single-file executable. It intentionally avoids one-file extraction at launch. The actual archive size and clean-machine behavior must be checked before calling the package release-ready.

## Development (Git Bash / MSYS2 UCRT64)

Install a compatible Python 3.11 environment and CPU PyTorch, then run:

    python -m pip install --upgrade pip
    python -m pip install torch --index-url https://download.pytorch.org/whl/cpu
    python -m pip install -r python_engine/requirements.txt
    PYTHONPATH=python_engine python -m pytest python_engine/tests -q
    PYTHONPATH=python_engine python -m gvr.main

## Model licensing

The Silero model repository currently publishes its model assets under CC BY-NC-SA 4.0. The portable artifact retains the upstream license files and attribution by including the upstream Silero model repository. This means the bundled model is for non-commercial use under those terms; commercial distribution requires separate permission or a separately licensed TTS model.
