"""TTS-рантайм: загрузка Silero, воркеры синтеза/планировщика, жизненный цикл.

Тяжёлые зависимости (torch, numpy, sounddevice) импортируются лениво внутри функций,
поэтому модуль импортируется без них ради тестов чистых хелперов (чексуммы, offline-комплект).
"""
from __future__ import annotations

import hashlib
import html
import logging
import os
import sys
import threading
import time

from . import config, state, voices
from .audio import AudioMixer

logger = logging.getLogger("gvr")

SAMPLE_RATE = config.SAMPLE_RATE

MODEL_DIR = os.path.join(config.ROOT_DIR, "models", "silero")
BUNDLED_MODEL_DIR = os.path.join(getattr(sys, "_MEIPASS", config.ROOT_DIR), "models", "silero")
REQUIRED_MODEL_FILES = (
    "hubconf.py",
    "models.yml",
    os.path.join("src", "silero", "model", "v5_6_ru.pt"),
)
CHECKSUMS_FILE = "SHA256SUMS"

model = None
device = None
mixer: AudioMixer | None = None
supported_letters: frozenset[str] = frozenset()


def parse_sha256sums(text: str) -> dict[str, str]:
    """Разбирает манифест в формате `sha256sum`: `<hex>  <relative/path>`."""
    result: dict[str, str] = {}
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split(None, 1)
        if len(parts) != 2:
            continue
        digest, rel_path = parts[0].lower(), parts[1].strip().lstrip("*")
        if len(digest) == 64 and all(c in "0123456789abcdef" for c in digest):
            result[rel_path.replace("\\", "/")] = digest
    return result


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def local_model_ready(model_root: str) -> bool:
    """Проверяет, что offline-комплект Silero на месте."""
    return all(os.path.isfile(os.path.join(model_root, rel)) for rel in REQUIRED_MODEL_FILES)


def verify_sha256sums(model_root: str, manifest_name: str = CHECKSUMS_FILE) -> bool:
    """Проверяет файлы модели по SHA256SUMS, если манифест есть. Возвращает True, если проверка была."""
    manifest = os.path.join(model_root, manifest_name)
    if not os.path.isfile(manifest):
        logger.warning("[TTS] Манифест %s не найден, чексуммы модели не проверены", manifest)
        return False
    with open(manifest, encoding="utf-8") as f:
        expected = parse_sha256sums(f.read())
    if not expected:
        raise RuntimeError(f"Пустой или некорректный манифест чексумм: {manifest}")
    for rel_path, digest in expected.items():
        full_path = os.path.join(model_root, rel_path)
        if not os.path.isfile(full_path):
            raise RuntimeError(f"Файл модели отсутствует: {full_path}")
        actual = sha256_file(full_path)
        if actual != digest:
            raise RuntimeError(
                f"Несовпадение SHA256 для {rel_path}: ожидалось {digest}, получено {actual}"
            )
    return True


def model_candidates() -> list[str]:
    """Кандидаты для offline-комплекта: GVR_SILERO_DIR → рядом с exe/скриптом → bundled (_internal)."""
    candidates: list[str] = []
    env_dir = os.environ.get("GVR_SILERO_DIR", "").strip()
    for directory in (env_dir, MODEL_DIR, BUNDLED_MODEL_DIR):
        if directory and directory not in candidates:
            candidates.append(directory)
    return candidates


def find_model_dir() -> str | None:
    """Возвращает первый готовый offline-комплект Silero."""
    for directory in model_candidates():
        if local_model_ready(directory):
            return directory
    return None


def _windows_short_path(path: str) -> str | None:
    """Короткое 8.3-имя пути Windows (ASCII), если оно включено на томе."""
    try:
        import ctypes

        buf = ctypes.create_unicode_buffer(32768)
        length = ctypes.windll.kernel32.GetShortPathNameW(path, buf, len(buf))
        if 0 < length < len(buf):
            return buf.value
    except Exception:
        pass
    return None


def _ascii_temp_bases() -> tuple[str, ...]:
    import tempfile

    return (
        tempfile.gettempdir(),
        os.environ.get("PUBLIC", ""),
        os.environ.get("PROGRAMDATA", ""),
    )


def _copy_to_ascii_temp(model_root: str) -> str | None:
    """Копирует комплект во временный ASCII-каталог (запасной путь, если нет 8.3-имён)."""
    import atexit
    import shutil
    import tempfile

    for base in _ascii_temp_bases():
        if not base or not base.isascii() or not os.path.isdir(base):
            continue
        try:
            tmp_dir = tempfile.mkdtemp(prefix="gvr-silero-", dir=base)
            dest = os.path.join(tmp_dir, "silero")
            shutil.copytree(
                model_root,
                dest,
                ignore=shutil.ignore_patterns("__pycache__", "*.pyc"),
            )
            atexit.register(shutil.rmtree, tmp_dir, ignore_errors=True)
            return dest
        except OSError:
            continue
    return None


def ascii_model_dir(model_root: str) -> str:
    """Возвращает ASCII-путь к offline-комплекту.

    torch.package.PackageImporter на Windows открывает .pt через fopen и не находит
    файл по пути с не-ASCII символами (например, кириллица в имени пользователя).
    Сначала пробуем короткое 8.3-имя, иначе копируем комплект во временный каталог.
    """
    if os.name != "nt" or model_root.isascii():
        return model_root
    short = _windows_short_path(model_root)
    if short and short.isascii() and os.path.isdir(short):
        return short
    copied = _copy_to_ascii_temp(model_root)
    if copied is not None:
        logger.info("[TTS] Модель скопирована в ASCII-путь для загрузки: %s", copied)
        return copied
    return model_root


def ascii_hub_dir(torch) -> str | None:
    """ASCII-каталог кэша torch.hub, если стандартный путь содержит не-ASCII символы."""
    hub_dir = torch.hub.get_dir()
    if os.name != "nt" or hub_dir.isascii():
        return None
    try:
        os.makedirs(hub_dir, exist_ok=True)
    except OSError:
        pass
    short = _windows_short_path(hub_dir)
    if short and short.isascii() and os.path.isdir(short):
        return short
    for base in _ascii_temp_bases():
        if not base or not base.isascii() or not os.path.isdir(base):
            continue
        try:
            dest = os.path.join(base, "gvr-torch-hub")
            os.makedirs(dest, exist_ok=True)
            return dest
        except OSError:
            continue
    return None


def load_silero_model(torch):
    """Загружает Silero TTS: из offline-комплекта models/silero, иначе из torch.hub."""
    local_dir = find_model_dir()
    if local_dir is not None:
        verify_sha256sums(local_dir)
        load_dir = ascii_model_dir(local_dir)
        logger.info("[TTS] Загрузка локальной модели Silero (%s)...", local_dir)
        model_obj, _ = torch.hub.load(
            load_dir,
            model='silero_tts',
            language='ru',
            speaker='v5_6_ru',
            source='local',
        )
        return model_obj
    logger.info("[TTS] Загрузка модели Silero (%s)...", config.SILERO_REPO)
    hub_dir = ascii_hub_dir(torch)
    if hub_dir is not None:
        logger.info("[TTS] Кэш torch.hub перенесён в ASCII-путь: %s", hub_dir)
        torch.hub.set_dir(hub_dir)
    try:
        model_obj, _ = torch.hub.load(
            repo_or_dir=config.SILERO_REPO,
            model='silero_tts',
            language='ru',
            speaker='v5_6_ru',
        )
    except Exception as e:
        raise RuntimeError(
            "Не удалось загрузить Silero TTS. Проверьте интернет, кэш torch.hub "
            "или положите offline-комплект в models/silero. "
            f"Причина: {e}"
        ) from e
    return model_obj


def sanitize_phrase(text: str, supported_letters: frozenset[str]) -> str:
    """Готовит реплику к SSML-синтезу Silero.

    Буквы вне алфавита модели (латиница и т.п.) заменяет пробелом: SSML-путь
    модели на них падает («Failed to parse SSML: 'NoneType' object has no
    attribute 'keys'» — convert_to_orig обращается к ext_alph=None). Звёздочки
    отбрасывает: это разметка эмфазы, а не текст реплики. Прочие неподдерживаемые
    символы (цифры, скобки) модель отбрасывает сама, их сохраняем.
    """
    out: list[str] = []
    for ch in text:
        if ch == "*":
            continue
        if ch.isalpha() and ch.lower() not in supported_letters:
            out.append(" ")
        else:
            out.append(ch)
    return "".join(out)


def init_runtime() -> None:
    """Загружает голоса, модель Silero и запускает аудио-поток."""
    global model, device, mixer, supported_letters
    voices.load_voices()
    import torch

    threads = config.resolve_torch_threads()
    torch.set_num_threads(threads)
    device = torch.device('cuda' if torch.cuda.is_available() else 'cpu')
    logger.info("[TTS] Устройство: %s, потоков torch: %d", device, threads)
    model = load_silero_model(torch)
    model.to(device)
    supported_letters = frozenset(ch for ch in model.symbols if ch.isalpha())
    # Прогрев, чтобы первая реплика не ждала инициализации модели
    with torch.inference_mode():
        model.apply_tts(text="Тест.", speaker="eugene", sample_rate=SAMPLE_RATE)
    mixer = AudioMixer(SAMPLE_RATE)


def synthesis_worker() -> None:
    import torch

    assert model is not None
    consecutive_errors = 0
    while True:
        item = state.text_queue.get()
        try:
            if item is None:
                break

            epoch, char_name, phrase, norm, preset = item
            frame_paused, frame_epoch = state.get_state()
            if frame_paused or epoch != frame_epoch or not state.is_norm_alive(norm):
                continue

            phrase = phrase.strip()
            if len(phrase) < 2:
                continue

            phrase = sanitize_phrase(phrase, supported_letters)
            if len(phrase.strip()) < 2:
                continue

            try:
                base_rate = int(preset["rate"].replace("%", ""))
                final_rate = int(base_rate * state.get_speed_multiplier())
                safe_text = html.escape(phrase)
                ssml_text = f'<speak><prosody pitch="{preset["pitch"]}" rate="{final_rate}%">{safe_text}</prosody></speak>'

                # inference_mode не даёт PyTorch копить графы и лишнюю память между репликами
                with torch.inference_mode():
                    audio = model.apply_tts(ssml_text=ssml_text, speaker=preset["speaker"], sample_rate=SAMPLE_RATE)

                frame_paused, frame_epoch = state.get_state()
                if frame_paused or epoch != frame_epoch or not state.is_norm_alive(norm):
                    del audio
                    continue

                audio_np = audio.cpu().numpy().astype("float32", copy=False)
                del audio
                state.put_drop_oldest(state.ready_audio_queue, (epoch, char_name, norm, audio_np))
                consecutive_errors = 0
            except Exception as e:
                consecutive_errors += 1
                logger.error("[TTS] Ошибка синтеза: %s", e)
                time.sleep(min(5.0, 0.5 * (2 ** (consecutive_errors - 1))))
        finally:
            state.text_queue.task_done()


def scheduler_worker() -> None:
    assert mixer is not None
    while True:
        item = state.ready_audio_queue.get()
        try:
            if item is None:
                break

            epoch, char_name, norm, audio_np = item
            frame_paused, frame_epoch = state.get_state()
            if frame_paused or epoch != frame_epoch or not state.is_norm_alive(norm):
                continue

            while not state.is_paused() and epoch == state.get_epoch() and not mixer.can_start_now(char_name):
                if not state.is_norm_alive(norm):
                    break
                time.sleep(0.05)

            frame_paused, frame_epoch = state.get_state()
            if frame_paused or epoch != frame_epoch or not state.is_norm_alive(norm):
                continue

            track = mixer.add_track(char_name, audio_np, norm)
            # Гонка: между проверкой и добавлением трека могли включить паузу или сменить эпоху
            frame_paused, frame_epoch = state.get_state()
            if frame_paused or epoch != frame_epoch or not state.is_norm_alive(norm):
                mixer.remove_track(track)
        finally:
            state.ready_audio_queue.task_done()


def start_workers() -> list[threading.Thread]:
    threads = [
        threading.Thread(target=synthesis_worker, name="gvr-tts", daemon=True),
        threading.Thread(target=scheduler_worker, name="gvr-scheduler", daemon=True),
    ]
    for t in threads:
        t.start()
    return threads


def stop_workers(threads) -> None:
    clear_all_queues()
    for q in (state.text_queue, state.ready_audio_queue):
        state.put_drop_oldest(q, None)
    for t in threads:
        t.join(timeout=2.0)


def clear_all_queues() -> None:
    state.clear_queues()
    if mixer is not None:
        mixer.clear()
