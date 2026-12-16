import asyncio
import difflib
import gc
import html
import json
import os
import re
import time
import threading
import queue
from collections import deque, Counter
import tkinter as tk
import keyboard
import mss
import numpy as np
import sounddevice as sd
import torch
import winocr
from PIL import Image

AREA_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "area.json")

FIXED_VOICES = {
    "люсия":   {"speaker": "kseniya", "pitch": "medium", "rate": "120%"},
    "lucia":   {"speaker": "kseniya", "pitch": "medium", "rate": "120%"},
    "джейсон": {"speaker": "aidar",   "pitch": "medium", "rate": "120%"},
    "jason":   {"speaker": "aidar",   "pitch": "medium", "rate": "120%"},
}

MALE_PRESETS = [
    {"speaker": "eugene", "pitch": "medium", "rate": "120%"},
    {"speaker": "eugene", "pitch": "low",    "rate": "116%"},
    {"speaker": "aidar",  "pitch": "low",    "rate": "122%"},
    {"speaker": "aidar",  "pitch": "high",   "rate": "122%"},
]

FEMALE_PRESETS = [
    {"speaker": "xenia",  "pitch": "medium", "rate": "120%"},
    {"speaker": "baya",   "pitch": "medium", "rate": "120%"},
    {"speaker": "xenia",  "pitch": "high",   "rate": "122%"},
    {"speaker": "baya",   "pitch": "low",    "rate": "116%"},
]

NARRATOR_PRESET = {"speaker": "eugene", "pitch": "medium", "rate": "122%"}

MALE_EXCEPTIONS = {
    "никита", "илья", "данила", "саша", "женя", "ваня", "петя", "коля", "вася",
    "дима", "серёжа", "сережа", "лёша", "леша", "миша", "гриша", "паша", "рома",
    "толя", "боря", "гена", "витя", "гоша", "жора", "костя", "стёпа", "степа",
    "тима", "фома", "лука", "кузьма", "савва", "гарсия", "рауль", "хосе", "луис"
}

IGNORE_LABELS = {
    "задание", "миссия", "цель", "подсказка", "управление", "внимание",
    "ошибка", "время", "счет", "счёт", "итог", "награда", "статус",
    "глава", "выбор", "ответ", "вопрос", "меню", "карта", "квест",
    "задача", "навык", "умение", "инвентарь", "диалог"
}

NON_NAME_WORDS = {
    "он", "она", "оно", "они", "это", "этот", "эта", "эти", "тот", "та", "те",
    "кто", "что", "как", "где", "когда", "почему", "зачем", "да", "нет", "ну",
    "вот", "там", "тут", "здесь", "уже", "ещё", "еще", "если", "но", "или",
    "так", "мой", "моя", "твой", "его", "ее", "её", "их", "наш", "ваш"
}

VOICES_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "voices.json")

assigned_voices = {}
male_counter = 0
female_counter = 0
voices_lock = threading.Lock()


def _normalize_char_name(name: str) -> str:
    s = re.sub(r'[^а-яА-ЯёЁa-zA-Z\s-]', ' ', name or '')
    s = re.sub(r'\s+', ' ', s).strip().lower()
    return s.replace('ё', 'е')


def _is_valid_preset(preset) -> bool:
    if not isinstance(preset, dict):
        return False
    speaker = preset.get("speaker")
    pitch = preset.get("pitch")
    rate = preset.get("rate")
    return (
        isinstance(speaker, str) and bool(speaker)
        and pitch in ("x-low", "low", "medium", "high", "x-high")
        and isinstance(rate, str) and re.fullmatch(r'\d{2,3}%', rate) is not None
    )


def load_voices():
    global assigned_voices
    assigned_voices = {}
    if os.path.exists(VOICES_FILE):
        try:
            with open(VOICES_FILE, "r", encoding="utf-8") as f:
                data = json.load(f)
            if isinstance(data, dict):
                cleaned = {}
                for name, preset in data.items():
                    if not isinstance(name, str) or not _is_valid_preset(preset):
                        continue
                    key = _normalize_char_name(name)
                    if key:
                        cleaned[key] = dict(preset)
                assigned_voices = cleaned
        except Exception:
            assigned_voices = {}


def _atomic_write_json(path, data):
    """Запись JSON через временный файл, чтобы не оставить битый файл при сбое."""
    tmp_path = path + ".tmp"
    try:
        with open(tmp_path, "w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False, indent=2)
        os.replace(tmp_path, path)
    except Exception:
        try:
            if os.path.exists(tmp_path):
                os.remove(tmp_path)
        except Exception:
            pass
        raise


def save_voices():
    try:
        _atomic_write_json(VOICES_FILE, assigned_voices)
    except Exception:
        pass


load_voices()

SPEED_MULTIPLIERS = [1.0, 1.15, 1.3]
current_speed_idx = 0
paused = False

# --- НАСТРОЙКИ ГОЛОСОВ ---
MAX_SIMULTANEOUS_VOICES = 1   # 1 = реплики идут строго по очереди, без «каши» из голосов
OVERLAP_START_RATIO = 1.0
MIN_STAGGER_SEC = 0.0

# Если текст пропал с экрана дольше этого времени — старая реплика гаснет,
# а устаревшие реплики в очередях больше не синтезируются и не проигрываются.
TEXT_GONE_GRACE = 1.2
FADE_OUT_SEC = 0.45
VISIBLE_NORM_RETENTION = 5.0
TEXT_QUEUE_MAXSIZE = 6
AUDIO_QUEUE_MAXSIZE = 3

text_queue = queue.Queue(maxsize=TEXT_QUEUE_MAXSIZE)
ready_audio_queue = queue.Queue(maxsize=AUDIO_QUEUE_MAXSIZE)

audio_epoch = 0
visibility_lock = threading.Lock()
visible_last_seen = {}


def put_drop_oldest(q: queue.Queue, item):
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


def update_visible_norms(norms):
    now = time.monotonic()
    with visibility_lock:
        for n in norms:
            visible_last_seen[n] = now
            # Сохраняем жизнь уже начатой реплике, даже если OCR слегка исказил текст
            for k in visible_last_seen:
                if k != n and _norms_similar(n, k):
                    visible_last_seen[k] = now
        cutoff = now - VISIBLE_NORM_RETENTION
        stale = [k for k, ts in visible_last_seen.items() if ts < cutoff]
        for k in stale:
            visible_last_seen.pop(k, None)


def is_norm_alive(norm: str) -> bool:
    if not norm:
        return False
    with visibility_lock:
        ts = visible_last_seen.get(norm)
    return ts is not None and (time.monotonic() - ts) <= TEXT_GONE_GRACE


def expire_missing_norms(visible_norms, min_age=0.2):
    """Помечает исчезнувшие реплики мёртвыми сразу после подтверждения новой."""
    now = time.monotonic()
    with visibility_lock:
        for n in list(visible_last_seen):
            if any(n == v or _norms_similar(n, v) for v in visible_norms):
                continue
            if now - visible_last_seen[n] >= min_age:
                visible_last_seen.pop(n, None)


def get_voice_for_character(name: str) -> dict:
    global male_counter, female_counter
    if not name:
        return dict(NARRATOR_PRESET)

    clean_name = _normalize_char_name(name)
    if not clean_name:
        return dict(NARRATOR_PRESET)

    if clean_name in FIXED_VOICES:
        return dict(FIXED_VOICES[clean_name])

    with voices_lock:
        existing = assigned_voices.get(clean_name)
        if _is_valid_preset(existing):
            return dict(existing)

        first_word = clean_name.split()[0]
        is_female = False

        if first_word in MALE_EXCEPTIONS:
            is_female = False
        elif any(w in clean_name for w in ["женщина", "девушка", "бабушка", "дама", "леди", "мисс", "миссис", "официантка", "кассирша", "полицейская"]):
            is_female = True
        elif any(w in clean_name for w in ["мужчина", "парень", "охранник", "коп", "полицейский", "бандит", "водитель", "продавец", "бармен"]):
            is_female = False
        elif first_word.endswith(('а', 'я')) and len(first_word) > 2:
            is_female = True

        presets = FEMALE_PRESETS if is_female else MALE_PRESETS
        counts = Counter()
        for v in assigned_voices.values():
            if _is_valid_preset(v):
                counts[(v["speaker"], v["pitch"], v["rate"])] += 1

        def pkey(p):
            return (p["speaker"], p["pitch"], p["rate"])

        min_count = min(counts[pkey(p)] for p in presets)
        candidates = [p for p in presets if counts[pkey(p)] == min_count]

        if is_female:
            preset = candidates[female_counter % len(candidates)]
            female_counter += 1
        else:
            preset = candidates[male_counter % len(candidates)]
            male_counter += 1

        # Копия пресета, чтобы не мутировать общий объект
        preset = dict(preset)
        assigned_voices[clean_name] = preset
        save_voices()
        return dict(preset)


def _enable_dpi_awareness():
    """На Windows включает DPI-awareness, чтобы координаты Tk совпадали с физическими пикселями mss."""
    if os.name != "nt":
        return
    try:
        import ctypes
        try:
            ctypes.windll.shcore.SetProcessDpiAwareness(2)
        except Exception:
            ctypes.windll.user32.SetProcessDPIAware()
    except Exception:
        pass


def _is_valid_area(area) -> bool:
    if not isinstance(area, dict):
        return False
    for key in ("left", "top", "width", "height"):
        val = area.get(key)
        if isinstance(val, bool) or not isinstance(val, int):
            return False
    return area["width"] > 0 and area["height"] > 0


def _area_within_monitors(area) -> bool:
    """Проверяет, что сохранённая область попадает в текущий виртуальный экран."""
    try:
        with mss.mss() as sct:
            mon = sct.monitors[0]
    except Exception:
        return True
    left = area["left"]
    top = area["top"]
    right = left + area["width"]
    bottom = top + area["height"]
    return (
        left >= mon["left"]
        and top >= mon["top"]
        and right <= mon["left"] + mon["width"]
        and bottom <= mon["top"] + mon["height"]
    )


def select_area():
    _enable_dpi_awareness()
    root = tk.Tk()
    root.attributes("-alpha", 0.3, "-fullscreen", True, "-topmost", True)
    root.configure(background='black')
    canvas = tk.Canvas(root, cursor="cross", bg="black", highlightthickness=0)
    canvas.pack(fill=tk.BOTH, expand=True)

    coords = {'x1': 0, 'y1': 0, 'x2': 100, 'y2': 100}
    rect = None
    cancelled = False

    def on_press(event):
        coords['x1'], coords['y1'] = event.x, event.y
        nonlocal rect
        rect = canvas.create_rectangle(event.x, event.y, event.x, event.y, outline='red', width=2)

    def on_drag(event):
        if rect:
            canvas.coords(rect, coords['x1'], coords['y1'], event.x, event.y)

    def on_release(event):
        coords['x2'], coords['y2'] = event.x, event.y
        root.destroy()

    def on_cancel(event):
        nonlocal cancelled
        cancelled = True
        root.destroy()

    canvas.bind("<ButtonPress-1>", on_press)
    canvas.bind("<B1-Motion>", on_drag)
    canvas.bind("<ButtonRelease-1>", on_release)
    root.bind("<Escape>", on_cancel)
    root.mainloop()

    if cancelled:
        return None

    area = {
        "left": min(coords['x1'], coords['x2']),
        "top": min(coords['y1'], coords['y2']),
        "width": max(10, abs(coords['x2'] - coords['x1'])),
        "height": max(10, abs(coords['y2'] - coords['y1']))
    }
    _atomic_write_json(AREA_FILE, area)
    return area


def get_area():
    if os.path.exists(AREA_FILE):
        try:
            with open(AREA_FILE, "r", encoding="utf-8") as f:
                saved_area = json.load(f)
            if not _is_valid_area(saved_area) or not _area_within_monitors(saved_area):
                raise ValueError("invalid area")
            print(f"\nНайдена область: {saved_area['width']}x{saved_area['height']} (X:{saved_area['left']}, Y:{saved_area['top']})")
            choice = input("Enter — использовать её, 'n' — выделить заново: ").strip().lower()
            if choice == "":
                return saved_area
        except Exception:
            pass
    print("\nВыделите мышкой зону субтитров на экране (Esc — отмена)...")
    while True:
        area = select_area()
        if area is not None:
            return area
        print("Выделение отменено. Попробуйте ещё раз.")


print("Загружаю Silero v5_6_ru...")
torch.set_num_threads(6)
device = torch.device('cuda' if torch.cuda.is_available() else 'cpu')
model, _ = torch.hub.load(
    repo_or_dir='snakers4/silero-models',
    model='silero_tts',
    language='ru',
    speaker='v5_6_ru'
)
model.to(device)
SAMPLE_RATE = 48000

print(f"Прогреваю модель на {device}...")
_ = model.apply_tts(text="Тест.", speaker="eugene", sample_rate=SAMPLE_RATE)


# --- МИКШЕР АУДИО-ПОТОКОВ (БЕЗ УДАЛЕНИЯ РЕПЛИК, С МЯГКИМ НАХЛЁСТОМ) ---
class AudioMixer:
    def __init__(self, sample_rate=48000):
        self.sample_rate = sample_rate
        self.active_tracks = []  # [{"char": str, "data": np.ndarray, "pos": int, "started_at": float}]
        self.lock = threading.Lock()
        self.stream = sd.OutputStream(
            samplerate=self.sample_rate,
            channels=1,
            dtype='float32',
            callback=self._callback,
            blocksize=1024
        )
        self.stream.start()

    def _callback(self, outdata, frames, time_info, status):
        outdata.fill(0)
        if paused:
            with self.lock:
                self.active_tracks.clear()
            return

        with self.lock:
            if not self.active_tracks:
                return

            # Если говорят 2 человека одновременно: первый (старый) чуть тише (0.55), новый громче (0.95)
            num_tracks = len(self.active_tracks)
            for idx, track in enumerate(self.active_tracks):
                data = track["data"]
                pos = track["pos"]
                remain = len(data) - pos
                if remain <= 0:
                    continue

                chunk_len = min(frames, remain)
                chunk = data[pos:pos + chunk_len]

                fade_total = track.get("fade_total", 0)
                if fade_total > 0:
                    left = track.get("fade_left", 0)
                    if left > 0:
                        lefts = left - np.arange(1, chunk_len + 1, dtype=np.float32)
                        gains = np.clip(lefts / float(fade_total), 0.0, 1.0)
                        outdata[:chunk_len, 0] += chunk * gains
                    track["fade_left"] = left - chunk_len
                else:
                    gain = 1.0
                    if num_tracks > 1:
                        gain = 0.55 if idx == 0 else 0.95
                    outdata[:chunk_len, 0] += chunk * gain

                track["pos"] += chunk_len

            # Мягкий лимитер, чтобы звук не хрипел при сложении двух голосов
            np.clip(outdata, -0.95, 0.95, out=outdata)

            # Убираем завершённые и доигравшие fade-out треки
            self.active_tracks = [
                t for t in self.active_tracks
                if t["pos"] < len(t["data"])
                and (t.get("fade_total", 0) <= 0 or t.get("fade_left", 0) > 0)
            ]

    def can_start_now(self, char_name: str) -> bool:
        with self.lock:
            if len(self.active_tracks) == 0:
                return True
            if len(self.active_tracks) >= MAX_SIMULTANEOUS_VOICES:
                return False

            # Один и тот же персонаж не перебивает сам себя
            for t in self.active_tracks:
                if t["char"].lower() == char_name.lower():
                    return False

            # Проверяем, достаточно ли уже прозвучала текущая фраза первого собеседника
            first = self.active_tracks[0]
            elapsed = time.monotonic() - first["started_at"]
            progress = first["pos"] / max(1, len(first["data"]))
            return elapsed >= MIN_STAGGER_SEC and progress >= OVERLAP_START_RATIO

    def add_track(self, char_name: str, audio_np: np.ndarray, norm: str = ""):
        with self.lock:
            self.active_tracks.append({
                "char": char_name,
                "norm": norm,
                "data": audio_np.astype(np.float32),
                "pos": 0,
                "started_at": time.monotonic(),
                "fade_total": 0,
                "fade_left": 0,
            })

    def fade_out_stale(self, is_alive_fn, duration=FADE_OUT_SEC):
        """Плавно гасит трек, если его текст пропал с экрана."""
        # Снимок под lock, а проверку is_alive_fn делаем вне lock,
        # чтобы не блокировать аудио-колбэк на время проверки видимости.
        with self.lock:
            snapshot = list(self.active_tracks)

        to_fade = []
        for track in snapshot:
            if track.get("fade_total", 0) > 0:
                continue
            norm = track.get("norm", "")
            if norm and not is_alive_fn(norm):
                to_fade.append(track)

        if not to_fade:
            return

        total = max(1, int(self.sample_rate * duration))
        with self.lock:
            alive_ids = {id(t) for t in self.active_tracks}
            for track in to_fade:
                if id(track) not in alive_ids:
                    continue
                if track.get("fade_total", 0) > 0:
                    continue
                track["fade_total"] = total
                track["fade_left"] = total

    def clear(self):
        with self.lock:
            self.active_tracks.clear()


mixer = AudioMixer(SAMPLE_RATE)


def synthesis_worker():
    while True:
        item = text_queue.get()
        try:
            if item is None:
                continue

            epoch, char_name, phrase, norm, preset = item
            if paused or epoch != audio_epoch or not is_norm_alive(norm):
                continue

            phrase = phrase.strip()
            if len(phrase) < 2:
                continue

            try:
                base_rate = int(preset["rate"].replace("%", ""))
                final_rate = int(base_rate * SPEED_MULTIPLIERS[current_speed_idx])
                safe_text = html.escape(phrase)
                ssml_text = f'<speak><prosody pitch="{preset["pitch"]}" rate="{final_rate}%">{safe_text}</prosody></speak>'

                # inference_mode не даёт PyTorch копить графы и лишнюю память между репликами
                with torch.inference_mode():
                    audio = model.apply_tts(ssml_text=ssml_text, speaker=preset["speaker"], sample_rate=SAMPLE_RATE)

                if paused or epoch != audio_epoch or not is_norm_alive(norm):
                    del audio
                    continue

                audio_np = audio.cpu().numpy().astype(np.float32, copy=False)
                del audio
                put_drop_oldest(ready_audio_queue, (epoch, char_name, norm, audio_np))
            except Exception as e:
                print(f"[Ошибка синтеза]: {e}")
        finally:
            text_queue.task_done()


def scheduler_worker():
    while True:
        item = ready_audio_queue.get()
        try:
            if item is None:
                continue

            epoch, char_name, norm, audio_np = item
            if paused or epoch != audio_epoch or not is_norm_alive(norm):
                continue

            while not paused and epoch == audio_epoch and not mixer.can_start_now(char_name):
                if not is_norm_alive(norm):
                    break
                time.sleep(0.05)

            if paused or epoch != audio_epoch or not is_norm_alive(norm):
                continue

            mixer.add_track(char_name, audio_np, norm)
        finally:
            ready_audio_queue.task_done()


threading.Thread(target=synthesis_worker, daemon=True).start()
threading.Thread(target=scheduler_worker, daemon=True).start()


def clear_all_queues():
    for q in (text_queue, ready_audio_queue):
        while True:
            try:
                q.get_nowait()
                q.task_done()
            except queue.Empty:
                break
    mixer.clear()


def change_speed():
    global current_speed_idx
    current_speed_idx = (current_speed_idx + 1) % len(SPEED_MULTIPLIERS)
    mult = SPEED_MULTIPLIERS[current_speed_idx]
    print(f"[Скорость речи]: x{mult}")


def reset_voices():
    global male_counter, female_counter
    with voices_lock:
        assigned_voices.clear()
        save_voices()
        male_counter = 0
        female_counter = 0
    print("[Голоса второстепенных персонажей сброшены]")


def toggle_pause():
    global paused, audio_epoch
    paused = not paused
    audio_epoch += 1
    clear_all_queues()
    with visibility_lock:
        visible_last_seen.clear()
    if paused and torch.cuda.is_available():
        torch.cuda.empty_cache()
    print("[Пауза]" if paused else "[Продолжаю чтение]")


keyboard.add_hotkey('F8', reset_voices)
keyboard.add_hotkey('F9', change_speed)
keyboard.add_hotkey('F10', toggle_pause)


def normalize_text(t: str) -> str:
    t = t.lower()
    t = re.sub(r'[^а-яёa-z0-9\s]', '', t)
    return re.sub(r'\s+', ' ', t).strip()


def is_already_spoken(phrase: str, history: deque, threshold=0.90, exact_set=None) -> bool:
    norm_new = normalize_text(phrase)
    if len(norm_new) < 2:
        return True

    # Быстрый путь: точное совпадение по множеству (O(1)) вместо перебора
    if exact_set is not None and norm_new in exact_set:
        return True

    for old_norm in history:
        # Дёшево отсеиваем заведомо разные фразы до дорогого SequenceMatcher
        if abs(len(norm_new) - len(old_norm)) > 8:
            continue
        if norm_new == old_norm:
            return True
        # Подстроку ищем только для достаточно длинных фраз, чтобы не терять короткие реплики
        if len(norm_new) >= 6 and (norm_new in old_norm or old_norm in norm_new):
            return True
        if difflib.SequenceMatcher(None, norm_new, old_norm).ratio() >= threshold:
            return True
    return False


def _norms_similar(a: str, b: str) -> bool:
    if a == b:
        return True
    if len(a) >= 6 and len(b) >= 6 and abs(len(a) - len(b)) <= 8:
        if a in b or b in a:
            return True
    if min(len(a), len(b)) < 4:
        return False
    if abs(len(a) - len(b)) > 8:
        return False
    return difflib.SequenceMatcher(None, a, b).ratio() >= 0.92


TERMINAL_PUNCT = ('.', '!', '?', '…', ')')

ACTION_START_RE = re.compile(
    r'^(?:нажми(?:те)?|удерживай(?:те)?|выбери(?:те)?|продолжить|пропустить|'
    r'поговорить|поговори(?:те)?|отправиться|отправляйся|отправляйтесь|'
    r'вернуться|вернись|вернитесь|найти|найди(?:те)?|осмотреться|осмотрись|осмотритесь|'
    r'открыть|открой(?:те)?|использовать|используй(?:те)?|проверить|проверь(?:те)?|'
    r'прочитать|прочитай(?:те)?|добраться|доберись|доберитесь|следуй(?:те)?|'
    r'закрыть|закрой(?:те)?|задание|цель|подсказка|награда|управление|внимание)\b',
    re.IGNORECASE
)


def _looks_like_character_name(s: str) -> bool:
    """Отличает имя персонажа от обычного текста с двоеточием внутри."""
    s = s.strip(" []()«»\"'`")
    if not s or len(s) > 30:
        return False
    low = s.lower()
    if low in IGNORE_LABELS or low in NON_NAME_WORDS:
        return False
    # В имени не должно быть знаков конца предложения и скобок
    if any(ch in s for ch in '.,!?…:;«»"\'()[]{}'):
        return False
    words = s.split()
    if not words or len(words) > 4:
        return False
    for w in words:
        if not w:
            return False
        # Каждое слово имени должно начинаться с заглавной буквы, цифры или скобки
        if not (w[0].isupper() or w[0].isdigit() or w[0] in '[-('):
            return False
        if re.fullmatch(r"[A-Za-zА-Яа-яЁё0-9\-'’]+", w) is None:
            return False
    return True


def _is_action_line(line: str) -> bool:
    st = line.strip()
    if not st:
        return True
    if st.startswith('(') and st.endswith(')'):
        return True
    if st.startswith('[') and st.endswith(']'):
        return True
    if st.startswith('{') and st.endswith('}'):
        return True
    if st.startswith('*') and st.endswith('*') and len(st) > 2:
        return True
    if st[0] in '•►▶➤→»>':
        return True
    if re.search(r'[\[\(]\s*(?:E|F|Q|R|T|G|V|X|C|B|Z|M|I|J|K|L|Esc|Enter|Space|Tab|Shift|Ctrl|Alt|ЛКМ|ПКМ|Пробел)\s*[\]\)]', st, re.IGNORECASE):
        return True
    low = st.lower().strip(' .!?…')
    if low in {"продолжить", "далее", "дальше", "пропустить", "назад", "выход",
               "выйти", "закрыть", "начать", "отмена", "пропуск"}:
        return True
    if ACTION_START_RE.match(st):
        return True
    if re.search(r'\b(?:нажми(?:те)?|удерживай(?:те)?)\b', low) and any(
        k in low for k in ("кнопк", "клавиш", "чтобы", "продолж", "пропуст")
    ):
        return True
    if re.match(r'^(?:esc|enter|space|tab|shift|ctrl|alt|лкм|пкм)\b', low):
        return True
    return False


def parse_subtitles(lines) -> list:
    utterances = []
    current_char = ""
    current_text = []

    def flush():
        nonlocal current_char, current_text
        if current_char and current_text:
            utter = " ".join(current_text).strip()
            if len(utter) >= 2:
                utterances.append((current_char, utter))
        current_text = []

    for raw_line in lines:
        text = str(raw_line.text).replace('：', ':').replace('∶', ':').replace('︰', ':')
        line = re.sub(r'\s+', ' ', text).strip()
        if len(line) < 2:
            continue

        # Действия и UI-подсказки не озвучиваем; если под репликой начинается
        # действие — закрываем реплику, чтобы нижние строки не приклеивались к ней.
        if _is_action_line(line):
            if current_char and current_text:
                flush()
                current_char = ""
            current_text = []
            continue

        if line.strip(' .!?…').lower() in IGNORE_LABELS:
            if current_char and current_text:
                flush()
                current_char = ""
            current_text = []
            continue

        split_match = re.match(r'^([^:;]{1,30}?)\s*[:;]\s*(.*)$', line)
        label = split_match.group(1).strip(" []()«»\"'`") if split_match else ""
        rest = split_match.group(2).strip() if split_match else ""
        label_low = label.lower()

        if split_match and label_low in IGNORE_LABELS and not current_char:
            continue

        is_speaker = False
        if split_match and label:
            if _looks_like_character_name(label):
                is_speaker = True
            elif label_low not in IGNORE_LABELS and label_low not in NON_NAME_WORDS:
                # OCR иногда теряет регистр у имени: принимаем однословную метку,
                # если это "имя:" без реплики или говорящий ещё не определён.
                if re.fullmatch(r"[A-Za-zА-Яа-яЁё][A-Za-zА-Яа-яЁё\-]{1,19}", label):
                    if not rest or not current_char:
                        is_speaker = True

        if is_speaker:
            flush()
            current_char = label
            current_text = [rest] if rest else []
            continue

        if not current_char:
            continue

        # Имя было на отдельной строке ("Донии:") — первая строка ниже это его реплика
        if not current_text:
            current_text = [line]
            continue

        # Строка без имени: решаем, продолжение реплики это или описание действия
        prev = current_text[-1]
        prev_finished = prev.endswith(TERMINAL_PUNCT)
        starts_lower = line[0].islower()
        if not prev_finished or starts_lower:
            current_text.append(line)
        # Иначе это отдельная инструкция/действие после законченной фразы — пропускаем

    flush()
    return utterances


def preprocess_for_ocr(pil_img):
    # OCR хорошо читает чёткий шрифт и в 1:1; апскейл только раздувает кадр и тормозит OCR
    if pil_img.mode != 'L':
        pil_img = pil_img.convert('L')
    return pil_img


async def main():
    area = get_area()
    print("\nГотово! Управление в игре:")
    print("  F8  — сбросить назначенные голоса массовки")
    print("  F9  — переключить скорость речи (1.0x / 1.15x / 1.3x)")
    print("  F10 — пауза и моментальный сброс очереди\n")

    spoken_history = deque(maxlen=25)
    spoken_exact = set()
    pending_phrases = {}
    last_gc = time.monotonic()
    last_bgra = None
    last_lines = None

    try:
        with mss.MSS() as sct:
            while True:
                if not paused:
                    frame_epoch = audio_epoch
                    try:
                        img = sct.grab(area)
                    except Exception as e:
                        print(f"[Ошибка захвата экрана]: {e}")
                        await asyncio.sleep(0.5)
                        continue

                    # Если кадр не изменился — не дёргаем OCR, переиспользуем прошлый результат
                    bgra = img.bgra
                    if last_bgra is not None and bgra == last_bgra and last_lines is not None:
                        res_lines = last_lines
                    else:
                        try:
                            # bgra (4 байта/пиксель): RGBA-декод с порядком каналов BGRA, затем перевод в grayscale
                            pil_img = Image.frombytes('RGBA', img.size, bgra, 'raw', 'BGRA').convert('L')
                            processed_img = preprocess_for_ocr(pil_img)
                            res = await winocr.recognize_pil(processed_img, 'ru')
                            res_lines = res.lines
                        except Exception as e:
                            print(f"[Ошибка OCR]: {e}")
                            await asyncio.sleep(0.2)
                            continue
                        last_bgra = bgra
                        last_lines = res_lines

                    if paused or frame_epoch != audio_epoch:
                        await asyncio.sleep(0.02)
                        continue
                    utterances = parse_subtitles(res_lines)

                    parsed = []
                    current_frame_norms = set()
                    for char_name, phrase in utterances:
                        if not char_name:
                            continue
                        norm = normalize_text(phrase)
                        if len(norm) < 2:
                            continue
                        parsed.append((char_name, phrase, norm))
                        current_frame_norms.add(norm)

                    # Сначала обновляем видимость текста, чтобы воркеры не отбросили свежую реплику
                    update_visible_norms(current_frame_norms)

                    confirmed_new = False
                    for char_name, phrase, norm in parsed:
                        if is_already_spoken(phrase, spoken_history, exact_set=spoken_exact):
                            continue

                        matched_key = None
                        for k in pending_phrases:
                            if _norms_similar(norm, k):
                                matched_key = k
                                break

                        if matched_key is not None:
                            seen_count = pending_phrases.pop(matched_key) + 1
                        else:
                            seen_count = 1

                        if seen_count >= 2:
                            spoken_history.append(norm)
                            spoken_exact.add(norm)
                            if len(spoken_exact) > 100:
                                spoken_exact = set(spoken_history)
                            preset = get_voice_for_character(char_name)
                            label = char_name if char_name else "Текст"
                            print(f"[{label} -> {preset['speaker']}]: {phrase}")
                            put_drop_oldest(text_queue, (frame_epoch, label, phrase, norm, preset))
                            confirmed_new = True
                        else:
                            pending_phrases[norm] = seen_count

                    # Новая реплика подтверждена — старую, пропавшую с экрана, гасим без долгой задержки
                    if confirmed_new:
                        expire_missing_norms(current_frame_norms, min_age=0.2)
                    # Если текст пропал с экрана — плавно гасим текущий голос
                    mixer.fade_out_stale(is_norm_alive, FADE_OUT_SEC)

                    pending_phrases = {k: v for k, v in pending_phrases.items() if k in current_frame_norms}

                    now = time.monotonic()
                    if now - last_gc > 5.0:
                        gc.collect()
                        if torch.cuda.is_available():
                            torch.cuda.empty_cache()
                        last_gc = now

                await asyncio.sleep(0.02)
    finally:
        try:
            mixer.stream.stop()
            mixer.stream.close()
        except Exception:
            pass
        try:
            keyboard.unhook_all_hotkeys()
        except Exception:
            pass


if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        print("\n[Выход]")
