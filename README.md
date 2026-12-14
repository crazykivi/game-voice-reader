# Game Voice Reader

Game Voice Reader — локальная Windows-программа для распознавания и озвучивания русских игровых диалогов.

Проект продолжает разработку на **Python**. Старую Go-реализацию и её инструменты сборки удаляем: поддерживается только Python-движок.

## Принципы

- **Полностью локальная работа:** OCR и синтез выполняются на компьютере; во время работы игры интернет не нужен.
- **Portable:** приложение запускается из собственной папки, без установки Python или отдельных библиотек.
- **Небольшой интерфейс:** выбор области экрана, F10 — пауза, F11 — повторный выбор области.
- **Диалоги персонажей:** отдельные назначения голосов, сохранение настроек, ограниченное перекрытие реплик.

## Текущий стек

- Python 3.11 runtime, упакованный PyInstaller в режиме `onedir`.
- Silero TTS v5_6_ru с локальным checkpoint.
- Windows OCR через `winocr`.
- `sounddevice` и NumPy для смешивания аудио.

## Разработка (Git Bash)

Из корня репозитория:

```bash
python -m pip install --upgrade pip
python -m pip install torch --index-url https://download.pytorch.org/whl/cpu
python -m pip install -r python_engine/requirements.txt
PYTHONPATH=python_engine python -m compileall -q python_engine
PYTHONPATH=python_engine python -m pytest python_engine/tests -q
PYTHONPATH=python_engine python -m gvr.main
```

Для локального запуска нужно заранее положить файлы Silero в `models/silero` рядом с корнем проекта. Скрипт не скачивает модель во время запуска.

## Portable-сборка

GitHub Actions workflow **Portable Windows package** собирает Windows x64 ZIP. В архив включаются Python runtime, CPU PyTorch, зависимости, Silero source/assets и checkpoint. В CI запускается self-test, который загружает локальную модель и синтезирует тестовую русскую фразу.

Это portable-папка с EXE и соседними файлами, а не один самораспаковывающийся EXE. Перемещать EXE отдельно от папки нельзя.

## Ограничения, которые ещё нужно проверить

- Реальное распознавание русской речи на чистой Windows-машине и наличие системной поддержки русского языка для Windows OCR.
- Вывод звука на реальное устройство.
- Отсутствие записей за пределами папки приложения.
- Итоговый размер архива и холодный запуск на компьютере без установленного Python/PyTorch.

## Лицензирование

Модельные материалы Silero распространяются по CC BY-NC-SA 4.0. Это ограничивает коммерческое распространение модели без отдельного разрешения правообладателя. Смотри `docs/THIRD-PARTY-NOTICES.md`.
