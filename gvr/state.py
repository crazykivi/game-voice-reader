"""Разделяемое состояние: пауза, эпоха аудио, история реплик, очереди, видимость."""
from __future__ import annotations

import logging
import queue
import threading
import time
from collections import deque

from . import config, parser

logger = logging.getLogger("gvr")

SPEED_MULTIPLIERS = list(config.DEFAULT_SETTINGS["speed_multipliers"])
current_speed_idx = 0

pause_event = threading.Event()
state_lock = threading.Lock()
audio_epoch = 0

# Единое окно истории озвученного: deque и множество синхронизируются через record_spoken
HISTORY_MAXLEN = config.HISTORY_MAXLEN
spoken_history: deque[str] = deque(maxlen=HISTORY_MAXLEN)
spoken_exact: set[str] = set()

TEXT_GONE_GRACE = config.TEXT_GONE_GRACE
SPOKEN_ALIVE_TTL = config.SPOKEN_ALIVE_TTL
VISIBLE_NORM_RETENTION = config.VISIBLE_NORM_RETENTION
TEXT_QUEUE_MAXSIZE = config.TEXT_QUEUE_MAXSIZE
AUDIO_QUEUE_MAXSIZE = config.AUDIO_QUEUE_MAXSIZE

text_queue: queue.Queue = queue.Queue(maxsize=TEXT_QUEUE_MAXSIZE)
ready_audio_queue: queue.Queue = queue.Queue(maxsize=AUDIO_QUEUE_MAXSIZE)

visibility_lock = threading.Lock()
visible_last_seen: dict[str, float] = {}
# Последняя подтверждённая реплика остаётся живой для TTS до вытеснения следующей
current_spoken_norm: str | None = None
current_spoken_at = 0.0


def is_paused() -> bool:
    return pause_event.is_set()


def get_epoch() -> int:
    with state_lock:
        return audio_epoch


def get_state() -> tuple[bool, int]:
    with state_lock:
        return pause_event.is_set(), audio_epoch


def record_spoken(norm: str) -> None:
    """Добавляет фразу в единое окно истории (deque + exact-множество)."""
    global current_spoken_norm, current_spoken_at
    evicted = None
    if len(spoken_history) >= HISTORY_MAXLEN:
        evicted = spoken_history.popleft()
    spoken_history.append(norm)
    spoken_exact.add(norm)
    if evicted is not None and evicted not in spoken_history:
        spoken_exact.discard(evicted)
    with visibility_lock:
        current_spoken_norm = norm
        current_spoken_at = time.monotonic()


def speed_multipliers() -> list[float]:
    configured = config.get_settings().get("speed_multipliers")
    if isinstance(configured, list) and configured:
        return [float(x) for x in configured]
    return SPEED_MULTIPLIERS


def get_speed_multiplier() -> float:
    speeds = speed_multipliers()
    return speeds[current_speed_idx % len(speeds)]


def change_speed() -> None:
    global current_speed_idx
    speeds = speed_multipliers()
    current_speed_idx = (current_speed_idx + 1) % len(speeds)
    logger.info("[Скорость речи]: x%s", speeds[current_speed_idx])


def put_drop_oldest(q: queue.Queue, item) -> None:
    """Кладёт элемент в ограниченную очередь, вытесняя самый старый."""
    while True:
        try:
            q.put_nowait(item)
            return
        except queue.Full:
            try:
                q.get_nowait()
                q.task_done()
            except queue.Empty:
                pass


def update_visible_norms(norms) -> None:
    now = time.monotonic()
    with visibility_lock:
        for n in norms:
            visible_last_seen[n] = now
            # Сохраняем жизнь уже начатой реплике, даже если OCR слегка исказил
            # текст или дописал мусор: сравниваем через norms_similar без
            # жёсткого префильтра по длине/краям.
            for k in list(visible_last_seen):
                if k != n and parser.norms_similar(n, k):
                    visible_last_seen[k] = now
        cutoff = now - VISIBLE_NORM_RETENTION
        stale = [k for k, ts in visible_last_seen.items() if ts < cutoff]
        for k in stale:
            visible_last_seen.pop(k, None)


def is_norm_alive(norm: str) -> bool:
    if not norm:
        return False
    now = time.monotonic()
    with visibility_lock:
        items = list(visible_last_seen.items())
        current = current_spoken_norm
        current_at = current_spoken_at
    for k, ts in items:
        if now - ts > TEXT_GONE_GRACE:
            continue
        if k == norm or parser.norms_similar(norm, k):
            return True
    # Подтверждённая реплика не должна пропадать из-за кратковременного
    # пропадания текста с экрана; она живёт, пока её не вытеснит следующая.
    if (
        current
        and now - current_at <= SPOKEN_ALIVE_TTL
        and (current == norm or parser.norms_similar(norm, current))
    ):
        return True
    return False


def expire_missing_norms(visible_norms, min_age: float = 0.2) -> None:
    """Помечает исчезнувшие реплики мёртвыми сразу после подтверждения новой."""
    now = time.monotonic()
    with visibility_lock:
        for n in list(visible_last_seen):
            if any(n == v or parser.norms_similar(n, v) for v in visible_norms):
                continue
            if now - visible_last_seen[n] >= min_age:
                visible_last_seen.pop(n, None)


def clear_queues() -> None:
    for q in (text_queue, ready_audio_queue):
        while True:
            try:
                q.get_nowait()
                q.task_done()
            except queue.Empty:
                break


def toggle_pause() -> None:
    """F10: тумблер паузы со сбросом эпохи, очередей и окна видимости."""
    from . import tts  # локальный импорт: tts зависит от state, а не наоборот

    global audio_epoch, current_spoken_norm
    with state_lock:
        if pause_event.is_set():
            pause_event.clear()
        else:
            pause_event.set()
        audio_epoch += 1
        now_paused = pause_event.is_set()
    tts.clear_all_queues()
    with visibility_lock:
        visible_last_seen.clear()
        current_spoken_norm = None
    logger.info("[Пауза]" if now_paused else "[Продолжаю чтение]")
