# Проверка локального TTS на Windows

Экспериментальная утилита `cmd/tts-bench` проверяет синтез русской речи через Go API sherpa-onnx и голос Piper Ruslan. Она изолирована от основного приложения и не участвует в обычной сборке `cmd/game-voice-reader`.

## Что потребуется

- Windows x64.
- Go версии, указанной в корневом `go.mod`.
- CGO и GCC из MinGW-w64, настроенный в `PATH`.
- DLL из Windows GNU-пакета sherpa-onnx.
- Модель Ruslan, скачиваемая отдельной командой.

Важно: sherpa-onnx Go API требует CGO. Windows-библиотека sherpa-onnx собрана для ABI `x86_64-pc-windows-gnu`, поэтому одного MSVC из Visual Studio Build Tools недостаточно. Для этого spike нужен совместимый MinGW-w64 GCC. Основная программа не импортирует sherpa-onnx и по-прежнему собирается отдельно.

## Подготовка модели

Из корня репозитория:

```powershell
.scriptsdownload-tts-model.ps1
```

Скрипт скачивает официальный архив sherpa-onnx и распаковывает его в:

```text
models/tts/vits-piper-ru_RU-ruslan-medium/
```

Загрузка выполняется только по явному запуску скрипта. Приложение и benchmark ничего не скачивают автоматически.

## Сборка benchmark

```powershell
$env:CGO_ENABLED = "1"
go mod download
go build -o .uild	ts-bench.exe .cmd	ts-bench
```

Скопируй DLL из Windows GNU-пакета рядом с exe:

```powershell
$moduleCache = go env GOMODCACHE
$dllDir = Join-Path $moduleCache "github.com/k2-fsa/sherpa-onnx-go-windows/v2@v2.0.4/lib/x86_64-pc-windows-gnu"
Copy-Item (Join-Path $dllDir "*.dll") .uild -Force
```

Если загрузчик Windows не находит DLL, проверь, что все DLL из указанного каталога лежат рядом с `tts-bench.exe`.

## Запуск

```powershell
.uild	ts-bench.exe -model-dir .models	tsits-piper-ru_RU-ruslan-medium -output-dir .	ts-bench-output -iterations 3 -threads 1
```

Параметры:

- `-model-dir` — каталог модели, обязательный.
- `-output-dir` — каталог WAV и JSON-отчёта.
- `-iterations` — число генераций одной фразы, включая первый запуск.
- `-threads` — число потоков вычислений, по умолчанию 1.
- `-corpus` — необязательный UTF-8 файл с одной фразой на строку. Пустые строки и строки с `#` в начале игнорируются.

Встроенный корпус содержит пять одинаковых тестовых фраз для повторяемости сравнения.

## Что измеряется

- Время загрузки модели.
- Время первой генерации каждой фразы.
- Время повторных генераций после первого запуска.
- Длительность полученного аудио и real-time factor (RTF).
- Working set процесса после загрузки модели и пиковый working set, зафиксированный Windows.

RTF меньше 1 означает, что синтез быстрее длительности готовой речи. Измерения относятся к конкретному компьютеру и окружению; результаты нельзя переносить на другие системы без повторного запуска.

Файлы `phrase-XX-run-YY.wav` нужны для субъективной оценки звучания. `results.json` содержит числовые метрики. Benchmark не воспроизводит звук и не выбирает движок автоматически.

## Ограничения эксперимента

- Проверяется один голос Piper Ruslan и CPU provider.
- Это не сравнение Piper CLI с sherpa-onnx по качеству: в данном сценарии используется одна и та же модель Piper, а sherpa-onnx — runtime/API.
- Никакие модели не коммитятся в репозиторий.
- Результаты не являются основанием для интеграции, пока не проверены звучание, скорость, RAM и стабильность на целевой Windows-системе.
- Перед распространением приложения нужно отдельно проверить лицензию конкретной модели голоса и условия распространения runtime DLL.
