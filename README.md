# Game Voice Reader

Озвучка игровых субтитров: экран → OCR (ru) → Silero TTS.

## Запуск

```powershell
py -12 -m pip install torch mss winocr sounddevice keyboard pillow numpy
py -12 voice_sub.py
```

Нужны Windows, Python 3.12 и русский язык OCR в системе. Модель Silero скачается при первом запуске (CUDA — быстрее).

## Управление

- `F8` — сбросить голоса
- `F9` — скорость речи
- `F10` — пауза / сброс очереди
- `Esc` — отмена выделения области

`area.json` и `voices.json` создаются рядом со скриптом.
