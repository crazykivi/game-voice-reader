"""Game Voice Reader — точка входа.

Основная логика разделена на модули пакета `gvr/`:
config, voices, parser, ocr, capture, state, audio, tts, main.
"""
from __future__ import annotations

import asyncio

from gvr.main import main


def run() -> None:
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        print("\n[Выход]")


if __name__ == "__main__":
    run()
