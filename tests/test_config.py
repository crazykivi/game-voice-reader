"""Тесты конфигурации: корень проекта в обычном и frozen-режиме."""
from __future__ import annotations

import os
import sys

from gvr import config


def test_root_dir_normal_points_to_project_root():
    root = config.resolve_root_dir(frozen=False)
    assert os.path.isfile(os.path.join(root, "voice_sub.py"))
    assert os.path.isdir(os.path.join(root, "gvr"))


def test_root_dir_frozen_uses_executable_dir(tmp_path):
    exe = tmp_path / "GameVoiceReader.exe"
    assert config.resolve_root_dir(frozen=True, executable=str(exe)) == str(tmp_path)


def test_root_dir_frozen_default_reads_sys_attributes(monkeypatch, tmp_path):
    exe = tmp_path / "GameVoiceReader.exe"
    monkeypatch.setattr(sys, "frozen", True, raising=False)
    monkeypatch.setattr(sys, "executable", str(exe))
    assert config.resolve_root_dir() == str(tmp_path)


def test_silero_repo_is_pinned_to_commit():
    repo = config.SILERO_REPO
    assert repo.startswith("snakers4/silero-models:")
    ref = repo.split(":", 1)[1]
    assert len(ref) == 40 and all(c in "0123456789abcdef" for c in ref)
