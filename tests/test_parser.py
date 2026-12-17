"""Тесты чистого парсера субтитров и действий (без Windows/torch)."""
from __future__ import annotations

from types import SimpleNamespace

from gvr import parser


def lines(*texts):
    return [SimpleNamespace(text=t) for t in texts]


def test_normalize_text_strips_punctuation_and_case():
    assert parser.normalize_text("  Привет, МИР!  ") == "привет мир"
    assert parser.normalize_text("Ёлка — 123") == "ёлка 123"


def test_looks_like_character_name_basic():
    assert parser.looks_like_character_name("Люсия")
    assert parser.looks_like_character_name("Джон Смит")
    assert not parser.looks_like_character_name("он")
    assert not parser.looks_like_character_name("Время")
    assert not parser.looks_like_character_name("Привет, как дела?")


def test_time_label_is_not_character_name():
    # Регресс: «19:45» не должно становиться персонажем «19»
    assert not parser.looks_like_character_name("19")
    parsed = parser.parse_subtitles(lines("19:45", "Обычный текст"))
    assert parsed == []


def test_hud_label_with_value_resets_active_character():
    parsed = parser.parse_subtitles(lines("Люсия: Привет!", "Время: 03:00"))
    assert parsed == [("Люсия", "Привет!")]


def test_ignore_label_does_not_stick_to_active_line():
    parsed = parser.parse_subtitles(lines("Люсия: Привет!", "Задание", "Найди выход"))
    assert parsed == [("Люсия", "Привет!")]


def test_character_name_on_separate_line():
    parsed = parser.parse_subtitles(lines("Донии:", "Я тебя знаю."))
    assert parsed == [("Донии", "Я тебя знаю.")]


def test_action_lines_are_skipped():
    parsed = parser.parse_subtitles(lines(
        "Люсия: Стой!",
        "[E] Открыть дверь",
        "Нажмите чтобы продолжить",
        "Люсия: Беги!",
    ))
    assert parsed == [("Люсия", "Стой!"), ("Люсия", "Беги!")]


def test_multiline_continuation():
    parsed = parser.parse_subtitles(lines(
        "Люсия: Это длинная реплика,",
        "которая продолжается.",
    ))
    assert parsed == [("Люсия", "Это длинная реплика, которая продолжается.")]


def test_is_action_line_variants():
    assert parser.is_action_line("[E] Открыть")
    assert parser.is_action_line("(вздыхает)")
    assert parser.is_action_line("Продолжить")
    assert parser.is_action_line("Нажмите на кнопку")
    assert not parser.is_action_line("Люсия: Привет!")


def test_needs_confirmation_high_confidence_single_frame():
    long_phrase = "Привет, это длинная законченная фраза."
    norm = parser.normalize_text(long_phrase)
    # Длинная фраза с точкой и без pending-префикса подтверждается с первого кадра
    assert parser.needs_confirmation(norm, long_phrase, {}) == 1


def test_needs_confirmation_typewriter_prefix_requires_two_frames():
    full = "Привет, это длинная законченная фраза."
    prefix = "привет это длинная"
    assert parser.needs_confirmation(
        parser.normalize_text(full), full, {prefix: 1}
    ) == 2


def test_needs_confirmation_short_or_unfinished_requires_two_frames():
    short = "Да."
    assert parser.needs_confirmation(parser.normalize_text(short), short, {}) == 2
    long_unfinished = "Привет, это длинная незаконченная фраза"
    assert parser.needs_confirmation(
        parser.normalize_text(long_unfinished), long_unfinished, {}
    ) == 2
