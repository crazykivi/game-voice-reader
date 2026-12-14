from __future__ import annotations

import sys

from gvr.main import main


def portable_self_test() -> int:
    import keyboard
    import mss
    import numpy
    import sounddevice
    import torch
    import winocr
    from PIL import Image
    from gvr.config import AppConfig
    from gvr.main import load_model
    from gvr.runtime import SAMPLE_RATE

    config = AppConfig()
    required = (config.root / "models" / "silero" / "hubconf.py", config.root / "models" / "silero" / "models.yml", config.root / "models" / "silero" / "src" / "silero" / "model" / "v5_6_ru.pt")
    missing = [str(path) for path in required if not path.is_file()]
    if missing:
        raise FileNotFoundError("Offline assets missing: " + ", ".join(missing))
    model = load_model(config)
    with torch.inference_mode():
        audio = model.apply_tts(
            text="Проверка автономной сборки.",
            speaker="aidar",
            sample_rate=SAMPLE_RATE,
        )
    if audio is None or audio.numel() == 0:
        raise RuntimeError("Silero не вернула аудиоданные")
    print(f"Portable self-test passed: {audio.numel()} samples")
    return 0


if __name__ == "__main__":
    if "--portable-self-test" in sys.argv:
        raise SystemExit(portable_self_test())
    main()
