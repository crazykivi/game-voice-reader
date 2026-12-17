# Game Voice Reader

Озвучка игровых субтитров: экран → OCR (ru) → Silero TTS.

## Требования

- Windows 10/11, Python 3.12.
- Русский пакет OCR: Параметры → Время и язык → Русский → Параметры языка → «Оптическое распознавание символов».
  Либо в PowerShell (от администратора):
  ```powershell
  Add-WindowsCapability -Online -Name Language.OCR~~~ru-RU~0.0.1.0
  ```
- Для ускорения на GPU — CUDA-сборка PyTorch. Обычный `pip install torch` на Windows
  ставит **CPU-колесо**, и CUDA не включится. Установите CUDA-колесо явно (cu124 — пример,
  выберите версию под вашу CUDA):
  ```powershell
  py -3.12 -m pip install torch --index-url https://download.pytorch.org/whl/cu124
  ```

## Установка

```powershell
py -3.12 -m pip install -r requirements.txt
```

PyTorch из `requirements.txt` ставится как обычное колесо (на Windows это CPU-сборка).
Для GPU установите CUDA-колесо отдельно (см. раздел «Требования»), оно заменит CPU-версию:
```powershell
py -3.12 -m pip install torch --index-url https://download.pytorch.org/whl/cu124
```

## Запуск

```powershell
py -3.12 voice_sub.py
```

Точка входа — `voice_sub.py`, вся логика находится в пакете `gvr/`
(`config`, `voices`, `parser`, `ocr`, `capture`, `tts`, `audio`, `state`, `main`).
Модель Silero скачается при первом запуске через `torch.hub` (нужен интернет);
без интернета можно использовать offline-комплект (см. ниже).

## Готовая сборка (.exe)

В релизах на GitHub прикладывается архив `game-voice-reader-<тег>-win64.zip`.
Распакуйте его и запустите `GameVoiceReader.exe` — Python и зависимости внутри.

- Сборка **только для Windows** (OCR завязан на системный Windows OCR).
- Это **CPU-сборка**: для GPU-режима запускайте из исходников с CUDA-версией torch (см. «Требования»).
- Русский пакет OCR всё равно должен быть установлен в Windows (см. «Требования»).
- Модель Silero включена в архив (offline-комплект в `models/silero`), интернет при первом запуске не нужен.
- `area.json`, `voices.json`, `settings.json` создаются рядом с `GameVoiceReader.exe`.
- `GameVoiceReader.exe --check` проверяет, что зависимости из сборки загружаются.

Сборка локально (из корня проекта):
```powershell
py -3.12 -m pip install -r requirements.txt pyinstaller
py -3.12 scripts/fetch_silero.py
py -3.12 -m PyInstaller --clean --noconfirm game_voice_reader.spec
```
Готовый каталог — `dist/GameVoiceReader/`. Автосборка — `.github/workflows/release.yml`
(по тегу `v*` или вручную через `workflow_dispatch`).

## Управление

- `F8` — сбросить назначенные голоса массовки.
- `F9` — скорость речи (по умолчанию 1.0x / 1.15x / 1.3x).
- `F10` — пауза / продолжить. Это тумблер: повторное нажатие снимает паузу и сбрасывает очередь.
- Хоткеи по умолчанию — `F8`/`F9`/`F10`; их можно переназначить в `settings.json` (`hotkeys`).
- `Ctrl+C` в консоли — выход.
- Выделение области: зажмите ЛКМ и протяните по зоне субтитров; `Esc` — отмена.
  После отмены `Enter` — попробовать снова, `q` — выход.
  Если область уже сохранена: `Enter` — использовать её, `n` — выделить заново.
- Слишком маленькое выделение (< 10×10 px) не сохраняется.

## Хоткеи и игры

`F8`/`F9`/`F10` — глобальные хоткеи и могут конфликтовать с биндами игр; при конфликте
переназначьте хоткей в `settings.json` (`hotkeys`: `reset_voices`, `change_speed`,
`toggle_pause`) или бинд в игре. Если игра запущена от администратора, а скрипт — нет,
хоткеи не сработают (ограничение UAC). В онлайн-играх с античитом использование
внешних скриптов/хоткеев может нарушать правила — на ваш риск.

## Файлы

`area.json` и `voices.json` создаются рядом со скриптом. `voices.json` задаёт голоса
имеющихся и новых персонажей и переопределяет встроенные голоса (`FIXED_VOICES`).
`rate` в пресете — в процентах, допустимо 80–160.

`settings.json` (рядом со скриптом, необязателен; путь можно задать через `GVR_SETTINGS_FILE`)
позволяет переопределить настройки: `fixed_voices`, `male_presets`, `female_presets`,
`narrator_preset`, `ignore_labels`, `action_pattern`, `hotkeys` (`reset_voices`,
`change_speed`, `toggle_pause`), `torch_threads` (0 — авто),
`max_simultaneous_voices`, `confirm_frames`,
`fade_out_sec`, `speed_multipliers`. В секции `profiles` можно описать профиль под
конкретную игру и выбрать его через `GVR_PROFILE=<имя>`.

### Offline-комплект модели Silero

Если интернета нет, положите файлы модели в `models/silero/`
(или путь в `GVR_SILERO_DIR`) — нужны `hubconf.py`, `models.yml` и
`src/silero/model/v5_6_ru.pt`. При наличии файла `models/silero/SHA256SUMS`
(строки `<sha256>  <путь>`) контрольные суммы проверяются перед загрузкой.
Модели распространяются под CC BY-NC-SA 4.0 — см. `docs/THIRD-PARTY-NOTICES.md`.

## Тесты и CI

```powershell
py -3.12 -m pip install -r requirements.txt ruff mypy
py -3.12 -m pytest -q
py -3.12 -m ruff check gvr tests
py -3.12 -m mypy
```

Тесты лежат в `tests/`. CI — `.github/workflows/ci.yml` (windows-latest).

## Диагностика

Логи идут в консоль (уровень INFO). Файл лога можно включить переменной окружения
`GVR_LOG_FILE=path\to\gvr.log`. Число потоков torch можно задать через
`GVR_TORCH_THREADS` (по умолчанию — авто, до 6).

## Лицензия

- Код проекта — MIT, см. `LICENSE`.
- Модели Silero TTS (включая `v5_6_ru`, в том числе в составе exe-сборки) —
  CC BY-NC-SA 4.0: атрибуция, некоммерческое использование, share-alike.
  См. `docs/THIRD-PARTY-NOTICES.md`. Коммерческое использование моделей
  требует отдельного разрешения правообладателя (Silero Team).
