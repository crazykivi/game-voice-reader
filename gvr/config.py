"""Настройки и константы Game Voice Reader.

Значения по умолчанию совместимы с прежним поведением `voice_sub.py`.
Пользовательские переопределения читаются из `settings.json` рядом со скриптом;
выбранный профиль (`profiles`) задаётся переменной окружения `GVR_PROFILE`.
"""
from __future__ import annotations

import copy
import json
import logging
import os
import sys
from typing import Any

logger = logging.getLogger("gvr.config")


def resolve_root_dir(frozen: bool | None = None, executable: str | None = None) -> str:
    """Каталог для area.json/voices.json/settings.json/models.

    В обычном запуске — корень проекта рядом с voice_sub.py, а в frozen-сборке
    PyInstaller — каталог рядом с .exe, чтобы настройки не терялись во временной папке.
    """
    if frozen is None:
        frozen = bool(getattr(sys, "frozen", False))
    if frozen:
        exe = executable if executable is not None else sys.executable
        return os.path.dirname(os.path.abspath(exe))
    return os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


ROOT_DIR = resolve_root_dir()
AREA_FILE = os.path.join(ROOT_DIR, "area.json")
VOICES_FILE = os.path.join(ROOT_DIR, "voices.json")
SETTINGS_FILE = os.path.join(ROOT_DIR, "settings.json")

MIN_AREA_SIZE = 10
MIN_RATE_PCT = 80
MAX_RATE_PCT = 160

# Сколько кадров подряд должна продержаться новая реплика, чтобы её озвучить.
# 2 снижает ложные срабатывания OCR, но добавляет задержку; 1 — быстрее,
# но рискованнее. Тредофф MAX_SIMULTANEOUS_VOICES=1 + drop-oldest: голос может
# немного отставать от картинки, а в быстрых диалогах старые реплики вытесняются.
# Для длинных законченных фраз без pending-префикса подтверждение с 1-го кадра
# разрешено отдельной эвристикой (см. parser.needs_confirmation).
CONFIRM_FRAMES = 2
HIGH_CONFIDENCE_MIN_LEN = 12

# Перцептивный кэш кадра: даунскейл в grayscale и допуск среднего отличия.
FRAME_SIG_SIZE = (64, 64)
FRAME_DIFF_THRESHOLD = 2.5

DEFAULT_FIXED_VOICES = {
    "люсия":   {"speaker": "kseniya", "pitch": "medium", "rate": "120%"},
    "лусия":   {"speaker": "kseniya", "pitch": "medium", "rate": "120%"},
    "lucia":   {"speaker": "kseniya", "pitch": "medium", "rate": "120%"},
    "джейсон": {"speaker": "aidar",   "pitch": "medium", "rate": "120%"},
    "jason":   {"speaker": "aidar",   "pitch": "medium", "rate": "120%"},
    "вики":    {"speaker": "baya",    "pitch": "medium", "rate": "120%"},
}

DEFAULT_MALE_PRESETS = [
    {"speaker": "eugene", "pitch": "medium", "rate": "120%"},
    {"speaker": "eugene", "pitch": "low",    "rate": "116%"},
    {"speaker": "aidar",  "pitch": "low",    "rate": "122%"},
    {"speaker": "aidar",  "pitch": "high",   "rate": "122%"},
]

DEFAULT_FEMALE_PRESETS = [
    {"speaker": "xenia",  "pitch": "medium", "rate": "120%"},
    {"speaker": "baya",   "pitch": "medium", "rate": "120%"},
    {"speaker": "xenia",  "pitch": "high",   "rate": "122%"},
    {"speaker": "baya",   "pitch": "low",    "rate": "116%"},
]

DEFAULT_NARRATOR_PRESET = {"speaker": "eugene", "pitch": "medium", "rate": "122%"}

MALE_EXCEPTIONS = {
    "никита", "илья", "данила", "саша", "женя", "ваня", "петя", "коля", "вася",
    "дима", "серёжа", "сережа", "лёша", "леша", "миша", "гриша", "паша", "рома",
    "толя", "боря", "гена", "витя", "гоша", "жора", "костя", "стёпа", "степа",
    "тима", "фома", "лука", "кузьма", "савва", "гарсия", "рауль", "хосе", "луис",
    "джованни"
}

# Женские имена, не подпадающие под эвристику окончаний «-а/-я»
FEMALE_EXCEPTIONS = {
    "вики", "мэри", "кэти", "дженни", "люси", "элли", "молли", "рози",
    "нэнси", "бэтти", "сьюзи", "долли", "пэгги", "келли", "холли", "элис",
    "кейт", "джоан", "тэсс"
}

DEFAULT_IGNORE_LABELS = [
    "задание", "миссия", "цель", "подсказка", "управление", "внимание",
    "ошибка", "время", "счет", "счёт", "итог", "награда", "статус",
    "глава", "выбор", "ответ", "вопрос", "меню", "карта", "квест",
    "задача", "навык", "умение", "инвентарь", "диалог", "трек",
]

NON_NAME_WORDS = {
    "он", "она", "оно", "они", "это", "этот", "эта", "эти", "тот", "та", "те",
    "кто", "что", "как", "где", "когда", "почему", "зачем", "да", "нет", "ну",
    "вот", "там", "тут", "здесь", "уже", "ещё", "еще", "если", "но", "или",
    "так", "мой", "моя", "твой", "его", "ее", "её", "их", "наш", "ваш"
}

DEFAULT_ACTION_PATTERN = (
    r'^(?:нажми(?:те)?|удерживай(?:те)?|выбери(?:те)?|продолжить|пропустить|'
    r'поговорить|поговори(?:те)?|отправиться|отправляйся|отправляйтесь|'
    r'вернуться|вернись|вернитесь|найти|найди(?:те)?|осмотреться|осмотрись|осмотритесь|'
    r'открыть|открой(?:те)?|использовать|используй(?:те)?|проверить|проверь(?:те)?|'
    r'прочитать|прочитай(?:те)?|добраться|доберись|доберитесь|следуй(?:те)?|'
    r'закрыть|закрой(?:те)?|задание|цель|подсказка|награда|управление|внимание)\b'
)

DEFAULT_HOTKEYS = {
    "reset_voices": "F8",
    "change_speed": "F9",
    "toggle_pause": "F10",
}

DEFAULT_SETTINGS: dict[str, Any] = {
    "fixed_voices": DEFAULT_FIXED_VOICES,
    "male_presets": DEFAULT_MALE_PRESETS,
    "female_presets": DEFAULT_FEMALE_PRESETS,
    "narrator_preset": DEFAULT_NARRATOR_PRESET,
    "ignore_labels": DEFAULT_IGNORE_LABELS,
    "action_pattern": DEFAULT_ACTION_PATTERN,
    "hotkeys": DEFAULT_HOTKEYS,
    "torch_threads": 0,  # 0 = авто (или GVR_TORCH_THREADS)
    "max_simultaneous_voices": 1,
    "confirm_frames": CONFIRM_FRAMES,
    "fade_out_sec": 0.45,
    "speed_multipliers": [1.0, 1.15, 1.3],
    "profiles": {},
}

SAMPLE_RATE = 48000
TEXT_GONE_GRACE = 2.0
# Сколько секунд подтверждённая реплика считается активной, даже если OCR
# ненадолго потерял её с экрана (иначе TTS выбрасывает фразу → тишина).
SPOKEN_ALIVE_TTL = 15.0
VISIBLE_NORM_RETENTION = 5.0
TEXT_QUEUE_MAXSIZE = 6
AUDIO_QUEUE_MAXSIZE = 3
HISTORY_MAXLEN = 100

# Фиксированный коммит вместо плавающего master (тега v4.0 в репозитории нет)
SILERO_REPO = "snakers4/silero-models:e382298387332f2bf461fe6eadfde99104611b0c"

_settings: dict[str, Any] | None = None


def _env_int(name: str, default: int) -> int:
    try:
        return int(os.environ.get(name, "") or default)
    except ValueError:
        return default


def atomic_write_json(path: str, data) -> None:
    """Запись JSON через временный файл, чтобы не оставить битый файл при сбое."""
    tmp_path = path + ".tmp"
    try:
        with open(tmp_path, "w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False, indent=2)
        os.replace(tmp_path, path)
    except Exception:
        try:
            if os.path.exists(tmp_path):
                os.remove(tmp_path)
        except OSError as e:
            logger.warning("[FS] Не удалось удалить %s: %s", tmp_path, e)
        raise


def _apply_overrides(settings: dict[str, Any], data: dict[str, Any]) -> None:
    fixed = data.get("fixed_voices")
    if isinstance(fixed, dict):
        # Локальный импорт: voices импортирует config на уровне модуля
        from . import voices

        valid_fixed: dict[str, dict[str, Any]] = {}
        for name, preset in fixed.items():
            if isinstance(preset, dict) and voices._is_valid_preset(preset):
                valid_fixed[str(name).lower()] = dict(preset)
            else:
                logger.warning("[CONFIG] Пропущен невалидный fixed_voices['%s']: %r", name, preset)
        if valid_fixed:
            settings["fixed_voices"] = valid_fixed
    for key in ("male_presets", "female_presets"):
        presets = data.get(key)
        if isinstance(presets, list):
            valid = [dict(p) for p in presets if isinstance(p, dict)]
            if valid:
                settings[key] = valid
    narrator = data.get("narrator_preset")
    if isinstance(narrator, dict):
        settings["narrator_preset"] = dict(narrator)
    labels = data.get("ignore_labels")
    if isinstance(labels, list):
        valid_labels = [s.strip().lower() for s in labels if isinstance(s, str) and s.strip()]
        if valid_labels:
            settings["ignore_labels"] = valid_labels
    pattern = data.get("action_pattern")
    if isinstance(pattern, str) and pattern:
        settings["action_pattern"] = pattern
    hotkeys = data.get("hotkeys")
    if isinstance(hotkeys, dict):
        merged = dict(settings["hotkeys"])
        for key, value in hotkeys.items():
            if isinstance(key, str) and isinstance(value, str) and value.strip():
                merged[key] = value.strip()
        settings["hotkeys"] = merged
    threads = data.get("torch_threads")
    if isinstance(threads, int) and not isinstance(threads, bool) and threads >= 0:
        settings["torch_threads"] = threads
    max_voices = data.get("max_simultaneous_voices")
    if isinstance(max_voices, int) and not isinstance(max_voices, bool) and max_voices >= 1:
        settings["max_simultaneous_voices"] = max_voices
    confirm = data.get("confirm_frames")
    if isinstance(confirm, int) and not isinstance(confirm, bool) and confirm >= 1:
        settings["confirm_frames"] = confirm
    fade = data.get("fade_out_sec")
    if isinstance(fade, (int, float)) and not isinstance(fade, bool) and fade > 0:
        settings["fade_out_sec"] = float(fade)
    speeds = data.get("speed_multipliers")
    if isinstance(speeds, list):
        valid_speeds = [float(s) for s in speeds if isinstance(s, (int, float)) and not isinstance(s, bool) and s > 0]
        if valid_speeds:
            settings["speed_multipliers"] = valid_speeds


def load_settings(path: str | None = None, profile: str | None = None) -> dict[str, Any]:
    """Читает settings.json, накатывает выбранный профиль поверх базы."""
    settings = copy.deepcopy(DEFAULT_SETTINGS)
    file_path = path or os.environ.get("GVR_SETTINGS_FILE", "") or SETTINGS_FILE
    data: Any = {}
    try:
        with open(file_path, encoding="utf-8") as f:
            data = json.load(f)
    except FileNotFoundError:
        data = {}
    except Exception as e:
        logger.warning("[CONFIG] Не удалось прочитать %s: %s", file_path, e)
        data = {}
    if not isinstance(data, dict):
        return settings

    _apply_overrides(settings, data)
    profiles = data.get("profiles")
    settings["profiles"] = profiles if isinstance(profiles, dict) else {}
    chosen = profile if profile is not None else os.environ.get("GVR_PROFILE", "").strip()
    if chosen and isinstance(profiles, dict):
        profile_data = profiles.get(chosen)
        if isinstance(profile_data, dict):
            _apply_overrides(settings, profile_data)
        else:
            logger.warning("[CONFIG] Профиль '%s' не найден в %s", chosen, file_path)
    return settings


def get_settings() -> dict[str, Any]:
    global _settings
    if _settings is None:
        _settings = load_settings()
    return _settings


def set_settings(settings: dict[str, Any] | None) -> None:
    global _settings
    _settings = settings


def resolve_torch_threads(settings: dict[str, Any] | None = None) -> int:
    """Число потоков torch: settings.torch_threads → GVR_TORCH_THREADS → авто (до 6)."""
    s = settings if settings is not None else get_settings()
    configured = s.get("torch_threads", 0)
    if not isinstance(configured, int) or isinstance(configured, bool) or configured <= 0:
        configured = _env_int("GVR_TORCH_THREADS", 0)
    if configured > 0:
        return configured
    return max(1, min(6, os.cpu_count() or 4))
