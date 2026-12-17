"""Тесты декодирования BGRA-кадра и перцептивного сравнения."""
from __future__ import annotations

import pytest

from gvr import ocr

pytest.importorskip("PIL")
pytest.importorskip("numpy")


class _FakeShot:
    def __init__(self, bgra: bytes, size):
        self.bgra = bgra
        self.size = size


def test_decode_bgra_frame_channel_order():
    # Пиксель чистого красного в BGRA: B=0, G=0, R=255, A=255.
    # Если каналы перепутать (RGBA-порядок), получится синий с той же яркостью,
    # но проверим именно яркость L ≈ 0.299*255 по BGRX-весам, а не по RGB-порядку:
    # для синего пикселя BGRA=(255,0,0,255) L по BGRX должна дать ~0.114*255≈29.
    red_shot = _FakeShot(bytes([0, 0, 255, 255]) * 4, (2, 2))
    blue_shot = _FakeShot(bytes([255, 0, 0, 255]) * 4, (2, 2))
    img_red = ocr.decode_bgra_frame(red_shot)
    img_blue = ocr.decode_bgra_frame(blue_shot)
    assert img_red.mode == "L"
    assert 70 <= img_red.getpixel((0, 0)) <= 85      # ~0.299*255
    assert 25 <= img_blue.getpixel((0, 0)) <= 35     # ~0.114*255


def test_frame_signature_and_similarity():
    from PIL import Image

    img = Image.new("L", (128, 128), color=120)
    sig = ocr.frame_signature(img)
    assert sig.shape == (64, 64)
    assert ocr.frames_similar(sig, sig)
    changed = ocr.frame_signature(Image.new("L", (128, 128), color=20))
    assert not ocr.frames_similar(sig, changed)
    assert not ocr.frames_similar(sig, None)
