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
