# Game Voice Reader

Game Voice Reader — локальная Windows-программа для распознавания и озвучивания русских игровых диалогов.

Проект продолжает разработку на **Python**. Старая Go-реализация и её инструменты удаляются; поддерживается только Python-движок.

## Принципы

- **Локальная работа:** OCR и синтез выполняются на компьютере; во время игры интернет не нужен.
- **Минимальное управление:** выбор области экрана, F10 — пауза, F11 — повторный выбор области.
- **Диалоги персонажей:** отдельные назначения голосов, сохранение настроек, ограниченное перекрытие реплик.

## Текущий стек

- Python 3.11.
- Silero TTS v5_6_ru с локальными модельными файлами.
- Windows OCR через `winocr`.
- `sounddevice` и NumPy для смешивания аудио.
- PyInstaller для portable-папки Windows x64.

## Разработка и запуск (Git Bash)

Из корня репозитория:

```bash
python -m pip install --upgrade pip
python -m pip install torch --index-url https://download.pytorch.org/whl/cpu
python -m pip install -r python_engine/requirements.txt
PYTHONPATH=python_engine python -m compileall -q python_engine
PYTHONPATH=python_engine python -m pytest python_engine/tests -q
PYTHONPATH=python_engine python -m gvr.main
```

Перед запуском положи файлы Silero в `models/silero` рядом с корнем проекта. Приложение не скачивает модель и не обращается к сети во время работы.

## Portable-сборка

GitHub Actions собирает Windows x64 portable-папку с Python runtime, CPU PyTorch, зависимостями и локальными файлами Silero. Результат — ZIP с `GameVoiceReader.exe` и необходимыми файлами рядом; это не single-file EXE.

Сборка проверяется запуском упакованного EXE с параметром `--portable-self-test`: он должен загрузить локальную модель и успешно синтезировать русскую фразу без сети. ZIP доступен как artifact workflow на 14 дней; при push тега `v*` архив прикладывается к GitHub Release.

Portable-сборка не может включить системный Windows OCR language pack. Для распознавания русского текста на целевой Windows-системе должен быть доступен русский языковой компонент Windows OCR.

## Лицензирование

Модельные материалы Silero распространяются по CC BY-NC-SA 4.0. Условия лицензии нужно учитывать при дальнейшем распространении модели. Подробности — в `docs/THIRD-PARTY-NOTICES.md`.
