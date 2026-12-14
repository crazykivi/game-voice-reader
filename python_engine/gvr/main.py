from __future__ import annotations
import asyncio, sys, threading, time
from collections import deque
from pathlib import Path
import mss, numpy as np, torch
from PIL import Image, ImageOps
from .audio import AudioMixer
from .config import AppConfig
from .runtime import SAMPLE_RATE, SpeechRuntime
from .subtitles import normalize_text, parse_subtitles
from .voices import SPEAKERS, VoicePreset, VoiceRegistry

def select_area():
    import tkinter as tk
    root = tk.Tk()
    root.attributes("-alpha", 0.28, "-fullscreen", True, "-topmost", True)
    root.configure(background="black")
    canvas = tk.Canvas(root, cursor="cross", bg="black", highlightthickness=0)
    canvas.pack(fill=tk.BOTH, expand=True)
    coords, rect = {"x1": 0, "y1": 0, "x2": 0, "y2": 0}, None
    def press(event):
        nonlocal rect
        coords["x1"], coords["y1"] = event.x_root, event.y_root
        rect = canvas.create_rectangle(event.x, event.y, event.x, event.y, outline="red", width=2)
    def drag(event):
        if rect is not None:
            canvas.coords(rect, coords["x1"] - root.winfo_rootx(), coords["y1"] - root.winfo_rooty(), event.x, event.y)
    def release(event):
        coords["x2"], coords["y2"] = event.x_root, event.y_root
        root.destroy()
    canvas.bind("<ButtonPress-1>", press); canvas.bind("<B1-Motion>", drag); canvas.bind("<ButtonRelease-1>", release)
    root.bind("<Escape>", lambda _: root.destroy()); root.mainloop()
    if coords["x2"] == coords["x1"] or coords["y2"] == coords["y1"]: return None
    return {"left": min(coords["x1"], coords["x2"]), "top": min(coords["y1"], coords["y2"]),
            "width": max(10, abs(coords["x2"] - coords["x1"])), "height": max(10, abs(coords["y2"] - coords["y1"]))}

def preprocess(image):
    width, height = image.size
    return ImageOps.grayscale(image.resize((max(1, int(width * 1.5)), max(1, int(height * 1.5))), Image.Resampling.BILINEAR))

def load_model(config):
    torch.set_num_threads(6)
    try: torch.set_num_interop_threads(1)
    except RuntimeError: pass
    bundle_root = Path(getattr(sys, "_MEIPASS", config.root))
    model_root = bundle_root / "models" / "silero"
    required = (
        model_root / "hubconf.py",
        model_root / "models.yml",
        model_root / "src" / "silero" / "model" / "v5_6_ru.pt",
    )
    missing = [str(path) for path in required if not path.is_file()]
    if missing:
        raise FileNotFoundError("Неполный offline-комплект Silero; отсутствуют: " + ", ".join(missing))
    torch.set_grad_enabled(False)
    model, _ = torch.hub.load(str(model_root), model="silero_tts", language="ru", speaker="v5_6_ru", source="local")
    with torch.inference_mode():
        model.apply_tts(text="Тест.", speaker="eugene", sample_rate=SAMPLE_RATE)
    return model

def preview_voice(model, preset, character):
    import sounddevice as sd
    phrase = f"Привет. Я {character}. Проверка выбранного голоса."
    safe = __import__("html").escape(phrase)
    ssml = f'<speak><prosody pitch="{preset.pitch}" rate="{preset.rate}%">{safe}</prosody></speak>'
    audio = model.apply_tts(ssml_text=ssml, speaker=preset.speaker, sample_rate=SAMPLE_RATE)
    sd.play(audio.detach().cpu().numpy().astype(np.float32).reshape(-1), SAMPLE_RATE, blocking=True)

def configure_character(registry, model, character):
    current = registry.get(character)
    print(f"\n{character}: {current.speaker}, {current.pitch}, {current.rate}%")
    if input("Настроить голос? [y/N]: ").strip().lower() not in ("y", "д", "да"): return
    for index, speaker in enumerate(SPEAKERS, 1): print(f"{index}. {speaker}")
    try: speaker = SPEAKERS[int(input("Голос: ").strip()) - 1]
    except (ValueError, IndexError): print("Пропуск."); return
    pitch = input("Высота low/medium/high [medium]: ").strip().lower() or "medium"
    if pitch not in ("low", "medium", "high"): pitch = "medium"
    try: rate = max(80, min(160, int(input("Скорость 80–160 [120]: ").strip() or "120")))
    except ValueError: rate = 120
    preset = VoicePreset(speaker, pitch, rate)
    print("Предпрослушивание..."); preview_voice(model, preset, character)
    if input("Сохранить голос? [Y/n]: ").strip().lower() not in ("n", "нет"):
        registry.assign(character, preset); print("Назначение сохранено в voices.json.")

async def run():
    config = AppConfig()
    area = config.load_area()
    if area is None:
        area = select_area()
        if area is None: print("Область не выбрана."); return
        config.save_area(area)
    print("Загружаю локальную модель Silero v5_6_ru...")
    model = load_model(config)
    voices = VoiceRegistry(config)
    print("Настройка основных персонажей:")
    configure_character(voices, model, "Джейсон")
    configure_character(voices, model, "Люсия")
    while input("Настроить голос другого персонажа? [y/N]: ").strip().lower() in ("y", "д", "да"):
        name = input("Имя персонажа: ").strip()
        if name: configure_character(voices, model, name)
    mixer = AudioMixer(); mixer.start()
    runtime = SpeechRuntime(model, voices, mixer); runtime.start()
    paused, change_area_requested = threading.Event(), threading.Event()
    def toggle_pause():
        if paused.is_set():
            runtime.resume(); paused.clear(); print("[Чтение продолжено]")
        else:
            runtime.pause(); paused.set(); print("[Пауза: аудио и очередь немедленно сброшены]")
    def request_area(): change_area_requested.set()
    import keyboard
    keyboard.add_hotkey("F10", toggle_pause); keyboard.add_hotkey("F11", request_area)
    print("\nF10 — пауза/продолжить; F11 — изменить область; Ctrl+C — выход.")
    spoken, pending = deque(maxlen=60), {}
    try:
        with mss.MSS() as capture:
            while True:
                if change_area_requested.is_set():
                    change_area_requested.clear()
                    new_area = select_area()
                    if new_area:
                        area = new_area; config.save_area(area); pending.clear()
                        print(f"[Область обновлена: {area}]")
                if not paused.is_set():
                    shot = capture.grab(area)
                    image = Image.frombytes("RGB", shot.size, shot.bgra, "raw", "BGRX")
                    started = time.perf_counter()
                    result = await __import__("winocr").recognize_pil(preprocess(image), "ru")
                    utterances = parse_subtitles([line.text for line in result.lines])
                    runtime.observe(utterances)
                    current = set()
                    for utterance in utterances:
                        key = normalize_text(utterance.character + " " + utterance.text)
                        if len(key) < 3: continue
                        current.add(key)
                        if key in spoken: continue
                        pending[key] = pending.get(key, 0) + 1
                        if pending[key] >= 2:
                            spoken.append(key); pending.pop(key, None)
                            preset = voices.get(utterance.character)
                            print(f"[{utterance.character} -> {preset.speaker}] {utterance.text}")
                            runtime.submit(utterance)
                    pending = {key: count for key, count in pending.items() if key in current}
                    elapsed = (time.perf_counter() - started) * 1000
                    if elapsed > 250: print(f"[OCR: {elapsed:.0f} мс]")
                await asyncio.sleep(0.08)
    finally:
        runtime.close(); mixer.stop()

def main():
    try: asyncio.run(run())
    except KeyboardInterrupt: print("\nЗавершение...")

if __name__ == "__main__": main()
