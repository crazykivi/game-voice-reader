"""Game Voice Reader — точка входа.

Основная логика разделена на модули пакета `gvr/`:
config, voices, parser, ocr, capture, state, audio, tts, main.
"""
from __future__ import annotations

import asyncio
import importlib
import sys

from gvr import tts
from gvr.main import main

for _stream in (sys.stdout, sys.stderr):
    if hasattr(_stream, "reconfigure"):
        _stream.reconfigure(encoding="utf-8", errors="replace")

CHECK_MODULES = (
    "tkinter",
    "PIL",
    "numpy",
    "mss",
    "winocr",
    "winrt",
    "keyboard",
    "sounddevice",
    "torch",
)


def self_check() -> int:
    """Проверяет, что зависимости и offline-модель (если есть) загружаются."""
    for name in CHECK_MODULES:
        importlib.import_module(name)
    model_dir = tts.find_model_dir()
    if model_dir is not None:
        import torch

        tts.verify_sha256sums(model_dir)
        model = tts.load_silero_model(torch)
        # Пробный синтез: проверяем не только импорты/загрузку, но и сам TTS
        with torch.inference_mode():
            model.apply_tts(text="Тест.", speaker="eugene", sample_rate=tts.SAMPLE_RATE)
        print(f"OK: зависимости и модель Silero загружены, синтез работает ({type(model).__name__})")
    else:
        print("OK: зависимости загружены (модель Silero будет скачана при запуске)")
    return 0


def run() -> None:
    if "--check" in sys.argv[1:]:
        raise SystemExit(self_check())
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        print("\n[Выход]")


if __name__ == "__main__":
    run()
