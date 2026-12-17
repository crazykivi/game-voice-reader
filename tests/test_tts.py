"""Тесты поиска offline-комплекта модели Silero."""
from __future__ import annotations

import os

from gvr import tts


def _make_model(root):
    for rel in tts.REQUIRED_MODEL_FILES:
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"stub")


def test_local_model_ready_requires_all_files(tmp_path):
    assert not tts.local_model_ready(str(tmp_path))
    _make_model(tmp_path)
    assert tts.local_model_ready(str(tmp_path))


def test_model_candidates_order_and_dedup(monkeypatch, tmp_path):
    env_dir = tmp_path / "env"
    monkeypatch.setenv("GVR_SILERO_DIR", str(env_dir))
    monkeypatch.setattr(tts, "MODEL_DIR", str(env_dir))
    monkeypatch.setattr(tts, "BUNDLED_MODEL_DIR", str(tmp_path / "bundled"))
    assert tts.model_candidates() == [str(env_dir), str(tmp_path / "bundled")]


def test_find_model_dir_prefers_env_then_bundled(monkeypatch, tmp_path):
    env_dir = tmp_path / "env"
    bundled = tmp_path / "bundled"
    monkeypatch.setenv("GVR_SILERO_DIR", str(env_dir))
    monkeypatch.setattr(tts, "MODEL_DIR", str(tmp_path / "missing"))
    monkeypatch.setattr(tts, "BUNDLED_MODEL_DIR", str(bundled))

    monkeypatch.setattr(tts, "local_model_ready", lambda d: False)
    assert tts.find_model_dir() is None

    _make_model(bundled)
    monkeypatch.setattr(
        tts, "local_model_ready", lambda d: all(
            os.path.isfile(os.path.join(d, rel)) for rel in tts.REQUIRED_MODEL_FILES
        )
    )
    assert tts.find_model_dir() == str(bundled)

    _make_model(env_dir)
    assert tts.find_model_dir() == str(env_dir)


def test_ascii_model_dir_keeps_ascii_path():
    ascii_path = "C:\\models\\silero"
    assert tts.ascii_model_dir(ascii_path) == ascii_path


def test_ascii_model_dir_uses_windows_short_path(monkeypatch):
    cyr = "C:\\Users\\Редько\\models"
    monkeypatch.setattr(tts.os, "name", "nt")
    monkeypatch.setattr(tts, "_windows_short_path", lambda p: r"C:\Users\26D3~1\models")
    monkeypatch.setattr(tts.os.path, "isdir", lambda p: True)
    assert tts.ascii_model_dir(cyr) == r"C:\Users\26D3~1\models"


def test_ascii_model_dir_copies_when_short_path_unavailable(monkeypatch):
    cyr = "C:\\Users\\Редько\\models"
    monkeypatch.setattr(tts.os, "name", "nt")
    monkeypatch.setattr(tts, "_windows_short_path", lambda p: None)
    monkeypatch.setattr(tts, "_copy_to_ascii_temp", lambda p: r"C:\Temp\gvr-silero-1\silero")
    assert tts.ascii_model_dir(cyr) == r"C:\Temp\gvr-silero-1\silero"


def test_ascii_hub_dir_uses_short_path(monkeypatch):
    class FakeHub:
        def get_dir(self):
            return "C:\\Users\\Редько\\.cache\\torch\\hub"

    class FakeTorch:
        hub = FakeHub()

    monkeypatch.setattr(tts.os, "name", "nt")
    monkeypatch.setattr(tts.os, "makedirs", lambda *a, **k: None)
    monkeypatch.setattr(tts, "_windows_short_path", lambda p: r"C:\Users\26D3~1\.cache\torch\hub")
    monkeypatch.setattr(tts.os.path, "isdir", lambda p: True)
    assert tts.ascii_hub_dir(FakeTorch()) == r"C:\Users\26D3~1\.cache\torch\hub"


def test_ascii_hub_dir_returns_none_for_ascii(monkeypatch):
    class FakeHub:
        def get_dir(self):
            return r"C:\torch\hub"

    class FakeTorch:
        hub = FakeHub()

    assert tts.ascii_hub_dir(FakeTorch()) is None
