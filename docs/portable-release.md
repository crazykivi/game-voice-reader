# Portable-сборка Windows x64

## Результат

Workflow `.github/workflows/portable.yml` собирает ZIP без установщика. Его можно запустить вручную через GitHub Actions или автоматически при push тега `v*`.

Артефакт содержит:

- `GameVoiceReader.exe`;
- DLL Sherpa-ONNX и ONNX Runtime;
- Tesseract OCR для Windows x64 и все DLL из его каталога приложения;
- только русскую модель `rus.traineddata` из `tessdata_fast`;
- Supertonic 3 INT8 и семь необходимых файлов модели;
- каталог `logs` как место для будущих локальных журналов.

Настройки приложения и назначения голосов создаются рядом с EXE: `settings.json` и `voices.json`. Никакой установщик, системный PATH или установленный Tesseract не требуются.

## Сторонние компоненты

- Tesseract OCR: UB Mannheim Windows build, Apache License 2.0 — https://github.com/UB-Mannheim/tesseract/wiki
- Russian traineddata: tesseract-ocr/tessdata_fast, Apache License 2.0 — https://github.com/tesseract-ocr/tessdata_fast
- Sherpa-ONNX: https://github.com/k2-fsa/sherpa-onnx
- Supertonic 3 model: https://github.com/k2-fsa/sherpa-onnx/releases/tag/tts-models

Версия Tesseract закреплена в workflow, чтобы сборка была воспроизводимой. Модель OCR скачивается из upstream-репозитория; TTS-модель закреплена именем архива.

## Проверки

Workflow проверяет наличие EXE, DLL, Tesseract, русского traineddata и каждого файла Supertonic-модели перед созданием ZIP. Он также запускает упакованный Tesseract с явным путём к `ocr/tessdata`.

Это проверка комплектности, а не полная проверка изоляции Windows. Перед релизом необходимо запустить ZIP на чистой Windows, проверить OCR/TTS и наблюдать файловые операции процесса, подтвердив отсутствие записей в AppData, LocalAppData, TEMP и реестре.

На данный момент приложение не реализует запись логов; каталог `logs` зарезервирован. Временные файлы workflow создаются только на одноразовом GitHub Actions runner и не относятся к runtime приложения.
