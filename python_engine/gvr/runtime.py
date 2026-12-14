from __future__ import annotations
import html, queue, re, threading, time
from dataclasses import dataclass
import numpy as np
from .audio import AudioMixer
from .subtitles import Utterance, normalize_text
from .voices import VoicePreset, VoiceRegistry

SAMPLE_RATE = 48000
@dataclass
class SpeechJob:
    utterance: Utterance
    preset: VoicePreset
    generation: int
    created_at: float
    key: str

class SpeechRuntime:
    def __init__(self, model, voices: VoiceRegistry, mixer: AudioMixer):
        self.model, self.voices, self.mixer = model, voices, mixer
        self.jobs, self.ready = queue.Queue(maxsize=32), queue.Queue(maxsize=8)
        self.stop_event = threading.Event()
        self.worker = threading.Thread(target=self._synthesis_worker, name="tts-synthesis", daemon=True)
        self.scheduler = threading.Thread(target=self._scheduler_worker, name="audio-scheduler", daemon=True)
        self.latest_seen, self.lock = {}, threading.Lock()
    def start(self): self.worker.start(); self.scheduler.start()
    def submit(self, utterance: Utterance):
        key, now = normalize_text(utterance.character + " " + utterance.text), time.monotonic()
        with self.lock: self.latest_seen[key] = now
        job = SpeechJob(utterance, self.voices.get(utterance.character), self.mixer.generation, now, key)
        try: self.jobs.put_nowait(job)
        except queue.Full:
            self._discard_oldest(self.jobs)
            try: self.jobs.put_nowait(job)
            except queue.Full: pass
    def observe(self, utterances):
        now = time.monotonic()
        with self.lock:
            for item in utterances: self.latest_seen[normalize_text(item.character + " " + item.text)] = now
            self.latest_seen = {key: seen for key, seen in self.latest_seen.items() if now - seen < 5}
        self.mixer.observe(utterances)
    def _is_fresh(self, job):
        if job.generation != self.mixer.generation or self.mixer.paused or time.monotonic() - job.created_at > 3: return False
        with self.lock: return time.monotonic() - self.latest_seen.get(job.key, 0) < 1.8
    def _synthesize(self, text, preset):
        safe = html.escape(re.sub(r"<[^>]+>", " ", text).strip())
        ssml = f'<speak><prosody pitch="{preset.pitch}" rate="{preset.rate}%">{safe}</prosody></speak>'
        import torch
        with torch.inference_mode():
            audio = self.model.apply_tts(ssml_text=ssml, speaker=preset.speaker, sample_rate=SAMPLE_RATE)
        if hasattr(audio, "detach"): audio = audio.detach().cpu().numpy()
        return np.asarray(audio, dtype=np.float32).reshape(-1)
    def _synthesis_worker(self):
        while not self.stop_event.is_set():
            try: job = self.jobs.get(timeout=0.1)
            except queue.Empty: continue
            try:
                if not self._is_fresh(job): continue
                samples = self._synthesize(job.utterance.text, job.preset)
                if samples.size and self._is_fresh(job):
                    try: self.ready.put((job, samples), timeout=0.1)
                    except queue.Full:
                        self._discard_oldest(self.ready)
                        try: self.ready.put_nowait((job, samples))
                        except queue.Full: pass
            except Exception as error: print(f"[TTS] {job.utterance.character}: {error}")
            finally: self.jobs.task_done()
    def _scheduler_worker(self):
        pending = []
        while not self.stop_event.is_set():
            try:
                pending.append(self.ready.get(timeout=0.05)); self.ready.task_done()
            except queue.Empty: pass
            pending = [(job, audio) for job, audio in pending if self._is_fresh(job)]
            for index, (job, audio) in enumerate(pending):
                if self.mixer.can_start(job.utterance.character):
                    if self.mixer.add(job.utterance.character, job.key, audio, job.generation): pending.pop(index)
                    break
            time.sleep(0.01)
    @staticmethod
    def _discard_oldest(target):
        try: target.get_nowait(); target.task_done()
        except queue.Empty: pass
    @staticmethod
    def _drain(target):
        while True:
            try: target.get_nowait(); target.task_done()
            except queue.Empty: return
    def pause(self):
        self.mixer.pause(); self._drain(self.jobs); self._drain(self.ready)
    def resume(self): self.mixer.resume()
    def close(self):
        self.stop_event.set(); self.worker.join(timeout=2); self.scheduler.join(timeout=2)
