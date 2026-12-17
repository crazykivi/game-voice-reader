"""Аудио-микшер: воспроизведение реплик по очереди, drop-oldest в очередях."""
from __future__ import annotations

import logging
import threading

from . import config

logger = logging.getLogger("gvr")


class AudioMixer:
    def __init__(self, sample_rate: int = config.SAMPLE_RATE, max_voices: int | None = None):
        import numpy as np
        import sounddevice as sd

        from .state import is_paused

        self._np = np
        self._is_paused = is_paused
        self.sample_rate = sample_rate
        if max_voices is None:
            max_voices = int(config.get_settings().get("max_simultaneous_voices", 1))
        self.max_simultaneous_voices = max(1, max_voices)
        self.active_tracks: list[dict] = []  # [{"char", "norm", "data", "pos", "fade_curve", "fade_pos"}]
        self.lock = threading.Lock()
        self.stream = sd.OutputStream(
            samplerate=self.sample_rate,
            channels=1,
            dtype='float32',
            callback=self._callback,
            blocksize=2048,
            latency='high'
        )
        self.stream.start()

    def _callback(self, outdata, frames, time_info, status):
        np = self._np

        outdata.fill(0)
        if status:
            logger.warning("[AUDIO] %s", status)
        if self._is_paused():
            with self.lock:
                self.active_tracks.clear()
            return

        with self.lock:
            if not self.active_tracks:
                return

            for track in self.active_tracks:
                data = track["data"]
                pos = track["pos"]
                remain = len(data) - pos
                if remain <= 0:
                    continue

                chunk_len = min(frames, remain)
                chunk = data[pos:pos + chunk_len]

                fade_curve = track.get("fade_curve")
                if fade_curve is not None:
                    fade_pos = track.get("fade_pos", 0)
                    end = min(fade_pos + chunk_len, len(fade_curve))
                    seg_len = end - fade_pos
                    if seg_len > 0:
                        outdata[:seg_len, 0] += chunk[:seg_len] * fade_curve[fade_pos:end]
                    track["fade_pos"] = fade_pos + chunk_len
                else:
                    outdata[:chunk_len, 0] += chunk

                track["pos"] += chunk_len

            # Мягкий лимитер (tanh) только если есть реальный пик/наложение,
            # чтобы не искажать одиночную дорожку без нужды
            if outdata.max() > 1.0 or outdata.min() < -1.0:
                np.tanh(outdata, out=outdata)

            # Убираем завершённые и доигравшие fade-out треки (in-place, без аллокаций)
            for i in range(len(self.active_tracks) - 1, -1, -1):
                t = self.active_tracks[i]
                fade = t.get("fade_curve")
                if t["pos"] >= len(t["data"]) or (fade is not None and t.get("fade_pos", 0) >= len(fade)):
                    del self.active_tracks[i]

    def can_start_now(self, char_name: str) -> bool:
        with self.lock:
            if len(self.active_tracks) >= self.max_simultaneous_voices:
                return False
            # Один и тот же персонаж не перебивает сам себя
            for t in self.active_tracks:
                if t["char"].lower() == char_name.lower():
                    return False
            return True

    def add_track(self, char_name: str, audio_np, norm: str = ""):
        np = self._np
        track = {
            "char": char_name,
            "norm": norm,
            "data": audio_np.astype(np.float32),
            "pos": 0,
            "fade_curve": None,
            "fade_pos": 0,
        }
        with self.lock:
            self.active_tracks.append(track)
        return track

    def remove_track(self, track) -> None:
        with self.lock:
            try:
                self.active_tracks.remove(track)
            except ValueError:
                pass

    def fade_out_stale(self, is_alive_fn, duration: float | None = None) -> None:
        """Плавно гасит трек, если его текст пропал с экрана."""
        if duration is None:
            duration = float(config.get_settings().get("fade_out_sec", 0.45))
        np = self._np
        # Снимок под lock, а проверку is_alive_fn делаем вне lock,
        # чтобы не блокировать аудио-колбэк на время проверки видимости.
        with self.lock:
            snapshot = list(self.active_tracks)

        to_fade = []
        for track in snapshot:
            if track.get("fade_curve") is not None:
                continue
            norm = track.get("norm", "")
            if norm and not is_alive_fn(norm):
                to_fade.append(track)

        if not to_fade:
            return

        total = max(1, int(self.sample_rate * duration))
        # Кривая fade предрасчитывается один раз, а не на каждом аудио-колбэке
        fade_curve = np.linspace(1.0, 0.0, total, dtype=np.float32)
        with self.lock:
            alive_ids = {id(t) for t in self.active_tracks}
            for track in to_fade:
                if id(track) not in alive_ids:
                    continue
                if track.get("fade_curve") is not None:
                    continue
                track["fade_curve"] = fade_curve
                track["fade_pos"] = 0

    def clear(self) -> None:
        with self.lock:
            self.active_tracks.clear()
