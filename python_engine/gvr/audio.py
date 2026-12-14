from __future__ import annotations
import threading, time
from dataclasses import dataclass
import numpy as np
from .subtitles import normalize_text

@dataclass
class Track:
    character: str
    key: str
    samples: np.ndarray
    position: int = 0
    started_at: float = 0.0
    last_seen_at: float = 0.0
    fading: bool = False

class AudioMixer:
    def __init__(self, sample_rate=48000, max_voices=2, overlap_ratio=0.65, min_stagger=0.55, disappearance_grace=1.5):
        self.sample_rate, self.max_voices = sample_rate, max_voices
        self.overlap_ratio, self.min_stagger, self.disappearance_grace = overlap_ratio, min_stagger, disappearance_grace
        self.tracks, self.lock = [], threading.RLock()
        self.paused, self.generation, self.stream = False, 0, None
    def start(self):
        import sounddevice as sd
        self.stream = sd.OutputStream(samplerate=self.sample_rate, channels=1, dtype="float32", callback=self.callback, blocksize=1024)
        self.stream.start()
    def callback(self, outdata, frames, time_info, status):
        outdata.fill(0); now = time.monotonic()
        with self.lock:
            if self.paused: self.tracks.clear(); return
            self.tracks = [track for track in self.tracks if track.position < len(track.samples)]
            count = len(self.tracks)
            for index, track in enumerate(self.tracks):
                chunk = min(frames, len(track.samples) - track.position)
                if chunk <= 0: continue
                gain = 1.0 if count == 1 else (0.55 if index == 0 else 0.85)
                age = now - track.last_seen_at
                if age > self.disappearance_grace:
                    gain *= max(0.0, 1.0 - (age - self.disappearance_grace) / 0.45); track.fading = True
                if track.fading and gain <= 0.001: track.position = len(track.samples); continue
                start = track.position; outdata[:chunk, 0] += track.samples[start:start + chunk] * gain; track.position += chunk
            np.clip(outdata, -0.95, 0.95, out=outdata)
            self.tracks = [track for track in self.tracks if track.position < len(track.samples)]
    def observe(self, utterances):
        now = time.monotonic()
        visible = {normalize_text(item.character + " " + item.text) for item in utterances}
        with self.lock:
            for track in self.tracks:
                if track.key in visible: track.last_seen_at = now
    def can_start(self, character):
        now = time.monotonic()
        with self.lock:
            self.tracks = [t for t in self.tracks if t.position < len(t.samples)]
            if not self.tracks: return True
            if len(self.tracks) >= self.max_voices or any(t.character.casefold() == character.casefold() for t in self.tracks): return False
            first = self.tracks[0]
            return now - first.started_at >= self.min_stagger and first.position / max(1, len(first.samples)) >= self.overlap_ratio
    def add(self, character, key, samples, generation):
        with self.lock:
            if self.paused or generation != self.generation or len(self.tracks) >= self.max_voices: return False
            now = time.monotonic()
            self.tracks.append(Track(character, key, np.asarray(samples, dtype=np.float32), 0, now, now))
            return True
    def pause(self):
        with self.lock: self.paused = True; self.generation += 1; self.tracks.clear(); return self.generation
    def resume(self):
        with self.lock: self.paused = False; self.generation += 1; return self.generation
    def stop(self):
        if self.stream is not None: self.stream.stop(); self.stream.close(); self.stream = None
