"""Тесты чистых хелперов TTS: чексуммы и offline-комплект (без torch)."""
from __future__ import annotations

import hashlib

import pytest

from gvr import tts

SUPPORTED = frozenset("абвгдежзийклмнопрстуфхцчшщъыьэюяё")


def test_sanitize_phrase_drops_foreign_letters():
    # Регресс: латиница в SSML-пути модели вызывала крах
    # «Failed to parse SSML: 'NoneType' object has no attribute 'keys'».
    result = tts.sanitize_phrase("полиция, HRP", SUPPORTED)
    assert "HRP" not in result
    assert result.startswith("полиция, ")
    assert tts.sanitize_phrase("VIP", SUPPORTED).strip() == ""


def test_sanitize_phrase_keeps_supported_text():
    assert tts.sanitize_phrase("Привет, как дела? (1/2)", SUPPORTED) == "Привет, как дела? (1/2)"


def test_sanitize_phrase_strips_stars():
    # Звёздочки — разметка эмфазы Silero, а не текст реплики
    assert tts.sanitize_phrase("ж*ир*ное", SUPPORTED) == "жирное"


def test_parse_sha256sums():
    digest = "a" * 64
    parsed = tts.parse_sha256sums(
        f"# comment\n{digest}  src/silero/model/v5_6_ru.pt\n"
        f"{'B' * 64} *hubconf.py\nbad line\n"
    )
    assert parsed == {
        "src/silero/model/v5_6_ru.pt": digest,
        "hubconf.py": "b" * 64,
    }


def test_local_model_ready(tmp_path):
    assert not tts.local_model_ready(str(tmp_path))
    for rel in tts.REQUIRED_MODEL_FILES:
        path = tmp_path / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"x")
    assert tts.local_model_ready(str(tmp_path))


def test_verify_sha256sums_ok(tmp_path):
    payload = b"model-bytes"
    model_file = tmp_path / "model.pt"
    model_file.write_bytes(payload)
    digest = hashlib.sha256(payload).hexdigest()
    (tmp_path / tts.CHECKSUMS_FILE).write_text(f"{digest}  model.pt\n", encoding="utf-8")
    assert tts.verify_sha256sums(str(tmp_path)) is True


def test_verify_sha256sums_mismatch_raises(tmp_path):
    (tmp_path / "model.pt").write_bytes(b"tampered")
    (tmp_path / tts.CHECKSUMS_FILE).write_text(f"{'0' * 64}  model.pt\n", encoding="utf-8")
    with pytest.raises(RuntimeError):
        tts.verify_sha256sums(str(tmp_path))


def test_verify_sha256sums_missing_manifest_warns(tmp_path):
    assert tts.verify_sha256sums(str(tmp_path)) is False
