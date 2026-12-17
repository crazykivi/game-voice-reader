"""Тесты дедупликации реплик и сравнения фраз."""
from __future__ import annotations

from collections import deque

from gvr import parser


def test_short_words_do_not_silence_longer_phrases():
    # Регресс: «он»→«телефон», «нет»→«интернет», «да»→«передача»
    for short, long_phrase in [("он", "телефон"), ("нет", "интернет"), ("да", "передача")]:
        history = deque([short])
        assert not parser.is_already_spoken(long_phrase, history), (short, long_phrase)


def test_short_words_in_new_phrase_do_not_silence_old_long_phrase():
    history = deque(["телефон"])
    assert not parser.is_already_spoken("он", history)


def test_exact_duplicate_detected():
    history = deque(["привет мир"])
    assert parser.is_already_spoken("Привет, мир!", history)


def test_exact_set_fast_path():
    history = deque()
    assert parser.is_already_spoken("Привет мир", history, exact_set={"привет мир"})
    assert not parser.is_already_spoken("Другая фраза", history, exact_set={"привет мир"})


def test_similar_long_phrases():
    assert parser.norms_similar("привет как дела", "привет как дела!")
    assert parser.norms_similar("привет как дела сегодня", "привет как дела сегодня")
    assert not parser.norms_similar("он", "телефон")


def test_typewriter_prefix_does_not_confirm_full_phrase():
    # Недописанный typewriter-префикс не должен совпадать с полной фразой
    prefix = "привет это длин"
    full = "привет это длинная законченная фраза"
    assert not parser.pending_match(full, prefix)
    assert not parser.pending_match(prefix, full)
    assert parser.pending_match(full, full)
    assert parser.pending_match("привет как дела", "привет как делам")
