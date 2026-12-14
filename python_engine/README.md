# Game Voice Reader — Python runtime

Локальный Python-движок приложения:

- Русский OCR через Windows OCR (`winocr`).
- Русский Silero v5_6_ru TTS с локальными модельными файлами.
- Один постоянный аудиопоток `sounddevice`, смешивающий до двух голосов.
- F10 приостанавливает чтение и очищает текущую очередь; F11 повторно выбирает область экрана.
- Назначения голосов персонажей сохраняются в `voices.json` рядом с корнем приложения.

## Запуск (Git Bash)

Установи Python 3.11 и CPU-версию PyTorch:

    python -m pip install --upgrade pip
    python -m pip install torch --index-url https://download.pytorch.org/whl/cpu
    python -m pip install -r python_engine/requirements.txt

Положи репозиторий Silero и checkpoint `v5_6_ru.pt` в `models/silero` в корне проекта, затем запусти:

    PYTHONPATH=python_engine python -m pytest python_engine/tests -q
    PYTHONPATH=python_engine python -m gvr.main

Приложение не скачивает модели во время запуска. Для реальной проверки OCR нужен русский языковой компонент Windows; для воспроизведения — доступное устройство вывода звука.

## Portable-сборка

Workflow `.github/workflows/portable.yml` собирает Windows x64 onedir-папку с Python, CPU PyTorch, зависимостями и Silero-моделью. Упакованный EXE проходит offline self-test загрузки модели и синтеза русской речи. Windows OCR language pack остаётся системной зависимостью.

## Лицензия модели

Условия лицензии Silero CC BY-NC-SA 4.0 применяются к соответствующим модельным материалам. См. `docs/THIRD-PARTY-NOTICES.md`.
