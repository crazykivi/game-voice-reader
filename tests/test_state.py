"""Тесты состояния: очередь drop-oldest, единое окно истории."""
from __future__ import annotations

import queue

from gvr import state


def test_put_drop_oldest_keeps_newest():
    q = queue.Queue(maxsize=3)
    for i in range(5):
        state.put_drop_oldest(q, i)
    items = []
    while not q.empty():
        items.append(q.get_nowait())
        q.task_done()
    assert items == [2, 3, 4]


def test_confirmed_norm_stays_alive_after_text_gone():
    old_history = list(state.spoken_history)
    old_exact = set(state.spoken_exact)
    old_visible = dict(state.visible_last_seen)
    old_current = state.current_spoken_norm
    old_at = state.current_spoken_at
    try:
        state.spoken_history.clear()
        state.spoken_exact.clear()
        state.visible_last_seen.clear()
        state.record_spoken("выглядишь супер садись давай")
        # Текст пропал с экрана, но реплика уже подтверждена — её нельзя бросать
        assert state.is_norm_alive("выглядишь супер садись давай")
        # Следующая реплика вытесняет предыдущую
        state.record_spoken("садись давай в машину")
        assert not state.is_norm_alive("выглядишь супер садись давай")
    finally:
        state.spoken_history.clear()
        state.spoken_history.extend(old_history)
        state.spoken_exact.clear()
        state.spoken_exact.update(old_exact)
        state.visible_last_seen.clear()
        state.visible_last_seen.update(old_visible)
        state.current_spoken_norm = old_current
        state.current_spoken_at = old_at


def test_visible_norm_stays_alive_for_ocr_variant():
    old_visible = dict(state.visible_last_seen)
    try:
        state.visible_last_seen.clear()
        state.update_visible_norms(["выглядишь супер садись давай"])
        state.update_visible_norms(["выглядишь стер садись давай машину"])
        assert state.is_norm_alive("выглядишь супер садись давай")
        assert state.is_norm_alive("выглядишь стер садись давай машину")
    finally:
        state.visible_last_seen.clear()
        state.visible_last_seen.update(old_visible)


def test_record_spoken_syncs_deque_and_set():
    old_history = list(state.spoken_history)
    old_exact = set(state.spoken_exact)
    try:
        state.spoken_history.clear()
        state.spoken_exact.clear()
        for i in range(state.HISTORY_MAXLEN + 5):
            state.record_spoken(f"фраза {i}")
        assert len(state.spoken_history) == state.HISTORY_MAXLEN
        assert set(state.spoken_history) == state.spoken_exact
        assert "фраза 0" not in state.spoken_exact
        assert f"фраза {state.HISTORY_MAXLEN + 4}" in state.spoken_exact
    finally:
        state.spoken_history.clear()
        state.spoken_history.extend(old_history)
        state.spoken_exact.clear()
        state.spoken_exact.update(old_exact)
