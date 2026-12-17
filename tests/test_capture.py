"""Тесты валидации области и отбраковки клика без drag."""
from __future__ import annotations

from gvr import capture


def test_is_valid_area():
    assert capture.is_valid_area({"left": 0, "top": 0, "width": 100, "height": 50})
    assert capture.is_valid_area({"left": -100, "top": -20, "width": 10, "height": 10})
    assert not capture.is_valid_area({"left": 0, "top": 0, "width": 0, "height": 50})
    assert not capture.is_valid_area({"left": 0, "top": 0, "width": -5, "height": 50})
    assert not capture.is_valid_area({"left": "0", "top": 0, "width": 10, "height": 10})
    assert not capture.is_valid_area({"left": True, "top": 0, "width": 10, "height": 10})
    assert not capture.is_valid_area(None)


def test_make_area_click_without_drag_rejected():
    assert capture.make_area(100, 100, 100, 100) is None
    assert capture.make_area(100, 100, 105, 105) is None
    assert capture.make_area(100, 100, 109, 200) is None


def test_make_area_normalizes_drag_direction():
    area = capture.make_area(200, 300, 100, 150)
    assert area == {"left": 100, "top": 150, "width": 100, "height": 150}


def test_make_area_supports_negative_monitor_coords():
    area = capture.make_area(-500, -200, -300, 0)
    assert area == {"left": -500, "top": -200, "width": 200, "height": 200}
