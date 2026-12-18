"""Тесты голосов: валидация пресетов, override FIXED_VOICES, гендер-эвристика."""
from __future__ import annotations

import pytest

from gvr import config, voices


@pytest.fixture(autouse=True)
def clean_voice_state():
    old_assigned = dict(voices.assigned_voices)
    old_male, old_female = voices.male_counter, voices.female_counter
    old_settings = config.get_settings()
    config.set_settings(config.load_settings(path="/nonexistent/settings.json"))
    voices.assigned_voices = {}
    voices.male_counter = 0
    voices.female_counter = 0
    try:
        yield
    finally:
        voices.assigned_voices = old_assigned
        voices.male_counter, voices.female_counter = old_male, old_female
        config.set_settings(old_settings)


def test_valid_preset_accepts_reasonable_rates():
    assert voices._is_valid_preset({"speaker": "eugene", "pitch": "medium", "rate": "100%"})
    assert voices._is_valid_preset({"speaker": "eugene", "pitch": "low", "rate": "80%"})
    assert voices._is_valid_preset({"speaker": "eugene", "pitch": "high", "rate": "160%"})


def test_valid_preset_rejects_out_of_range_and_malformed():
    assert not voices._is_valid_preset({"speaker": "eugene", "pitch": "medium", "rate": "10%"})
    assert not voices._is_valid_preset({"speaker": "eugene", "pitch": "medium", "rate": "999%"})
    assert not voices._is_valid_preset({"speaker": "eugene", "pitch": "medium", "rate": "79%"})
    assert not voices._is_valid_preset({"speaker": "eugene", "pitch": "medium", "rate": "161%"})
    assert not voices._is_valid_preset({"speaker": "eugene", "pitch": "weird", "rate": "100%"})
    assert not voices._is_valid_preset({"speaker": "", "pitch": "medium", "rate": "100%"})
    assert not voices._is_valid_preset("not a dict")


def test_voices_json_overrides_fixed_voices():
    # Регресс: assigned_voices должен иметь приоритет над FIXED_VOICES
    override = {"speaker": "baya", "pitch": "high", "rate": "150%"}
    voices.assigned_voices = {"люсия": dict(override)}
    got = voices.get_voice_for_character("Люсия", save=False)
    assert got == override


def test_fixed_voices_used_when_no_override():
    got = voices.get_voice_for_character("Джейсон", save=False)
    assert got["speaker"] == "aidar"


def test_gender_heuristic_female_and_male():
    female = voices.get_voice_for_character("Анна", save=False)
    assert female in config.DEFAULT_SETTINGS["female_presets"]
    male = voices.get_voice_for_character("Игорь", save=False)
    assert male in config.DEFAULT_SETTINGS["male_presets"]


def test_male_exception_names():
    # «Никита» заканчивается на «а», но это мужское имя
    got = voices.get_voice_for_character("Никита", save=False)
    assert got in config.DEFAULT_SETTINGS["male_presets"]


def test_unknown_character_assigned_and_reused():
    first = voices.get_voice_for_character("Стражник", save=False)
    second = voices.get_voice_for_character("Стражник", save=False)
    assert first == second
    assert "стражник" in voices.assigned_voices


def test_viki_is_female_and_ocr_variant_gets_same_voice():
    viki = voices.get_voice_for_character("Вики", save=False)
    assert viki in config.DEFAULT_SETTINGS["female_presets"]
    ocr_variant = voices.get_voice_for_character("ики", save=False)
    assert ocr_variant == viki


def test_ocr_variant_of_fixed_voice_reuses_fixed_preset():
    assert voices.get_voice_for_character("Джеисон", save=False) == voices.get_voice_for_character("Джейсон", save=False)
    assert voices.get_voice_for_character("Лусия", save=False) == voices.get_voice_for_character("Люсия", save=False)
