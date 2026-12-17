"""Game Voice Reader: OCR субтитров → Silero TTS.

Пакет разбит на модули с отложенными тяжёлыми импортами (torch, mss, winocr,
sounddevice, keyboard, PIL, numpy), чтобы чистую логику можно было тестировать
без Windows и без установленного TTS-стека.
"""
from __future__ import annotations

__all__ = [
    "audio",
    "capture",
    "config",
    "main",
    "ocr",
    "parser",
    "state",
    "tts",
    "voices",
]
