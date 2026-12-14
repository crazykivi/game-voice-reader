from __future__ import annotations

import numpy as np
import sounddevice
import torch
import winocr
import mss

from gvr.config import AppConfig
from gvr.main import load_model
from gvr.runtime import SAMPLE_RATE


def main() -> None:
    for name in ("recognize_pil",):
        if not callable(getattr(winocr, name, None)):
            raise RuntimeError(f"winocr.{name} is unavailable")

    with mss.MSS() as capture:
        if not capture.monitors:
            raise RuntimeError("Windows screen capture is unavailable")

    model = load_model(AppConfig())
    with torch.inference_mode():
        audio = model.apply_tts(
            text="Проверка работы русского синтеза речи.",
            speaker="aidar",
            sample_rate=SAMPLE_RATE,
        )

    if hasattr(audio, "detach"):
        audio = audio.detach().cpu().numpy()
    samples = np.asarray(audio, dtype=np.float32).reshape(-1)
    if samples.size == 0 or not np.isfinite(samples).all():
        raise RuntimeError("Silero returned empty or invalid audio")

    print(f"Windows runtime smoke test passed: {samples.size} samples at {SAMPLE_RATE} Hz")
    print("Windows OCR API, screen capture, audio dependencies and Russian TTS are available.")


if __name__ == "__main__":
    main()
