"""Реестр голосов персонажей и пресеты."""
from __future__ import annotations

import difflib
import json
import logging
import os
import re
import threading
from collections import Counter
from typing import Any, TypeGuard

from . import config

logger = logging.getLogger("gvr")

MIN_RATE_PCT = config.MIN_RATE_PCT
MAX_RATE_PCT = config.MAX_RATE_PCT

assigned_voices: dict[str, dict] = {}
male_counter = 0
female_counter = 0
voices_lock = threading.Lock()


def _normalize_char_name(name: str) -> str:
    s = re.sub(r'[^а-яА-ЯёЁa-zA-Z\s-]', ' ', name or '')
    s = re.sub(r'\s+', ' ', s).strip().lower()
    return s.replace('ё', 'е')


def _compact_name(name: str) -> str:
    return name.replace(' ', '').replace('-', '')


def _name_similarity(a: str, b: str) -> float:
    """Похожесть имён с поправкой на типичные OCR-искажения (пропуск/подмена буквы)."""
    ca, cb = _compact_name(a), _compact_name(b)
    if not ca or not cb:
        return 0.0
    if ca == cb:
        return 1.0
    if min(len(ca), len(cb)) < 3:
        return 0.0
    if abs(len(ca) - len(cb)) > 2:
        return 0.0
    if ca in cb or cb in ca:
        return 0.9
    return difflib.SequenceMatcher(None, ca, cb).ratio()


def _find_similar_name(name: str, candidates, threshold: float = 0.8) -> str | None:
    best_key = None
    best_score = 0.0
    for key in candidates:
        if key == name:
            continue
        score = _name_similarity(name, key)
        if score >= threshold and score > best_score:
            best_score = score
            best_key = key
    return best_key


def _is_valid_preset(preset) -> TypeGuard[dict]:
    if not isinstance(preset, dict):
        return False
    speaker = preset.get("speaker")
    pitch = preset.get("pitch")
    rate = preset.get("rate")
    if not (isinstance(speaker, str) and speaker):
        return False
    if pitch not in ("x-low", "low", "medium", "high", "x-high"):
        return False
    if not isinstance(rate, str):
        return False
    m = re.fullmatch(r'(\d{1,3})%', rate.strip())
    if m is None:
        return False
    pct = int(m.group(1))
    return MIN_RATE_PCT <= pct <= MAX_RATE_PCT


def load_voices(path: str | None = None) -> None:
    global assigned_voices
    voices_file = path or config.VOICES_FILE
    assigned_voices = {}
    if os.path.exists(voices_file):
        try:
            with open(voices_file, encoding="utf-8") as f:
                data = json.load(f)
            if isinstance(data, dict):
                cleaned = {}
                for name, preset in data.items():
                    if not isinstance(name, str) or not _is_valid_preset(preset):
                        continue
                    key = _normalize_char_name(name)
                    if key:
                        cleaned[key] = dict(preset)
                assigned_voices = cleaned
        except Exception as e:
            logger.warning("[VOICES] Не удалось прочитать %s: %s", voices_file, e)
            assigned_voices = {}


def save_voices(path: str | None = None) -> None:
    voices_file = path or config.VOICES_FILE
    try:
        config.atomic_write_json(voices_file, assigned_voices)
    except Exception as e:
        logger.warning("[VOICES] Не удалось сохранить %s: %s", voices_file, e)


def reset_voices() -> None:
    global male_counter, female_counter
    with voices_lock:
        assigned_voices.clear()
        save_voices()
        male_counter = 0
        female_counter = 0
    logger.info("[Голоса второстепенных персонажей сброшены]")


def get_voice_for_character(name: str, save: bool = True) -> dict:
    global male_counter, female_counter
    settings = config.get_settings()
    narrator = settings["narrator_preset"]
    fixed = settings["fixed_voices"]
    if not name:
        return dict(narrator)

    clean_name = _normalize_char_name(name)
    if not clean_name:
        return dict(narrator)

    with voices_lock:
        # Приоритет у voices.json: он переопределяет встроенные FIXED_VOICES
        existing = assigned_voices.get(clean_name)
        if _is_valid_preset(existing):
            return dict(existing)

        if clean_name in fixed:
            return dict(fixed[clean_name])

        # OCR часто теряет/подменяет букву в имени («ики» вместо «Вики»,
        # «Джеисон» вместо «Джейсон»): переиспользуем голос уже известного
        # персонажа, иначе одна реплика звучит разными голосами.
        similar_assigned = _find_similar_name(clean_name, list(assigned_voices))
        if similar_assigned is not None:
            preset = assigned_voices.get(similar_assigned)
            if _is_valid_preset(preset):
                return dict(preset)
        similar_fixed = _find_similar_name(clean_name, list(fixed))
        if similar_fixed is not None:
            preset = fixed.get(similar_fixed)
            if _is_valid_preset(preset):
                return dict(preset)

        first_word = clean_name.split()[0]
        is_female = False

        if first_word in config.MALE_EXCEPTIONS:
            is_female = False
        elif first_word in config.FEMALE_EXCEPTIONS or any(w in clean_name for w in ["женщина", "девушка", "бабушка", "дама", "леди", "мисс", "миссис", "официантка", "кассирша", "полицейская"]):
            is_female = True
        elif any(w in clean_name for w in ["мужчина", "парень", "охранник", "коп", "полицейский", "бандит", "водитель", "продавец", "бармен"]):
            is_female = False
        elif first_word.endswith(('а', 'я')) and len(first_word) > 2:
            is_female = True
        elif first_word.endswith('и') and len(first_word) > 2:
            # Несклоняемые женские имена (Вики, Мэри, Дженни...)
            is_female = True

        presets = settings["female_presets"] if is_female else settings["male_presets"]
        counts: Counter[tuple[str, str, str]] = Counter()
        for v in assigned_voices.values():
            if _is_valid_preset(v):
                counts[(v["speaker"], v["pitch"], v["rate"])] += 1

        def pkey(p: dict[str, Any]) -> tuple:
            return (p["speaker"], p["pitch"], p["rate"])

        min_count = min(counts[pkey(p)] for p in presets)
        candidates = [p for p in presets if counts[pkey(p)] == min_count]

        if is_female:
            preset = candidates[female_counter % len(candidates)]
            female_counter += 1
        else:
            preset = candidates[male_counter % len(candidates)]
            male_counter += 1

        # Копия пресета, чтобы не мутировать общий объект
        preset = dict(preset)
        assigned_voices[clean_name] = preset
        if save:
            save_voices()
        return dict(preset)
