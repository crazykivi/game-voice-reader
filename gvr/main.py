"""Точка входа: логирование, хоткеи, главный цикл захват → OCR → синтез."""
from __future__ import annotations

import asyncio
import logging
import os
import sys

from . import capture, config, ocr, parser, state, tts, voices

logger = logging.getLogger("gvr")


def setup_logging() -> None:
    fmt = "%(asctime)s %(message)s"
    handlers: list[logging.Handler] = [logging.StreamHandler()]
    log_file = os.environ.get("GVR_LOG_FILE", "").strip()
    if log_file:
        try:
            handlers.append(logging.FileHandler(log_file, encoding="utf-8"))
        except OSError as e:
            print(f"[LOG] Не удалось открыть {log_file}: {e}", file=sys.stderr)
    logging.basicConfig(level=logging.INFO, format=fmt, datefmt="%H:%M:%S", handlers=handlers, force=True)


def register_hotkeys() -> None:
    import keyboard

    hotkeys = config.get_settings()["hotkeys"]
    keyboard.add_hotkey(hotkeys.get("reset_voices", "F8"), voices.reset_voices)
    keyboard.add_hotkey(hotkeys.get("change_speed", "F9"), state.change_speed)
    keyboard.add_hotkey(hotkeys.get("toggle_pause", "F10"), state.toggle_pause)


def unregister_hotkeys() -> None:
    try:
        import keyboard
        keyboard.unhook_all_hotkeys()
    except Exception as e:
        logger.warning("[HOTKEY] Не удалось снять хоткеи: %s", e)


async def main() -> None:
    setup_logging()
    settings = config.get_settings()
    confirm_frames = int(settings.get("confirm_frames", config.CONFIRM_FRAMES))
    import mss
    import winocr

    try:
        area = capture.get_area()
    except KeyboardInterrupt:
        return

    logger.info("\nГотово! Управление в игре:")
    logger.info("  %s  — сбросить назначенные голоса массовки", settings["hotkeys"].get("reset_voices", "F8"))
    logger.info("  %s  — переключить скорость речи", settings["hotkeys"].get("change_speed", "F9"))
    logger.info("  %s — пауза / продолжить (сброс очереди)\n", settings["hotkeys"].get("toggle_pause", "F10"))

    tts.init_runtime()
    assert tts.mixer is not None
    threads: list = []
    pending_phrases: dict[str, int] = {}
    last_sig = None
    last_lines: list | None = None
    frame_similar = False
    try:
        threads = tts.start_workers()
        register_hotkeys()
        with mss.MSS() as sct:
            while True:
                frame_paused, frame_epoch = state.get_state()
                if not frame_paused:
                    try:
                        img = sct.grab(area)
                    except Exception as e:
                        logger.error("[CAPTURE] Ошибка захвата экрана: %s", e)
                        await asyncio.sleep(0.5)
                        continue

                    try:
                        pil_img = ocr.decode_bgra_frame(img)
                    except Exception as e:
                        logger.error("[OCR] Ошибка декодирования кадра: %s", e)
                        await asyncio.sleep(0.2)
                        continue

                    # Перцептивный кэш: сравниваем даунскейл в grayscale с допуском,
                    # чтобы анимированный фон не заставлял перезапускать OCR каждый кадр
                    sig = ocr.frame_signature(pil_img)
                    frame_similar = (
                        last_sig is not None
                        and last_lines is not None
                        and ocr.frames_similar(sig, last_sig)
                    )
                    if frame_similar:
                        res_lines = last_lines
                    else:
                        try:
                            processed_img = ocr.preprocess_for_ocr(pil_img)
                            res = await winocr.recognize_pil(processed_img, 'ru')
                            res_lines = res.lines
                        except Exception as e:
                            logger.warning("[OCR] Ошибка распознавания: %s", e)
                            await asyncio.sleep(0.2)
                            continue
                        last_sig = sig
                        last_lines = res_lines

                    if state.is_paused() or frame_epoch != state.get_epoch():
                        await asyncio.sleep(0.02)
                        continue
                    if res_lines is None:
                        res_lines = []
                    utterances = parser.parse_subtitles(res_lines)

                    parsed = []
                    current_frame_norms = set()
                    for char_name, phrase in utterances:
                        if not char_name:
                            continue
                        norm = parser.normalize_text(phrase)
                        if len(norm) < 2:
                            continue
                        parsed.append((char_name, phrase, norm))
                        current_frame_norms.add(norm)

                    # Сначала обновляем видимость текста, чтобы воркеры не отбросили свежую реплику
                    state.update_visible_norms(current_frame_norms)

                    confirmed_new = False
                    for char_name, phrase, norm in parsed:
                        if parser.is_already_spoken(phrase, state.spoken_history, exact_set=state.spoken_exact):
                            continue

                        matched_key = None
                        for k in pending_phrases:
                            # Строгое совпадение между кадрами: иначе недописанный
                            # typewriter-префикс подтвердит полную фразу слишком рано
                            if parser.pending_match(norm, k):
                                matched_key = k
                                break

                        if matched_key is not None:
                            seen_count = pending_phrases.pop(matched_key) + 1
                        else:
                            seen_count = 1

                        frames_needed = parser.needs_confirmation(
                            norm, phrase, pending_phrases, confirm_frames=confirm_frames
                        )
                        if seen_count >= frames_needed:
                            state.record_spoken(norm)
                            preset = voices.get_voice_for_character(char_name)
                            logger.info("[%s -> %s]: %s", char_name, preset['speaker'], phrase)
                            state.put_drop_oldest(
                                state.text_queue,
                                (frame_epoch, char_name, phrase, norm, preset),
                            )
                            confirmed_new = True
                        else:
                            pending_phrases[norm] = seen_count

                    # Новая реплика подтверждена — старую, пропавшую с экрана, гасим без долгой задержки
                    if confirmed_new:
                        state.expire_missing_norms(current_frame_norms, min_age=0.2)
                    # Если текст пропал с экрана — плавно гасим текущий голос
                    tts.mixer.fade_out_stale(state.is_norm_alive)

                    pending_phrases = {k: v for k, v in pending_phrases.items() if k in current_frame_norms}

                # Адаптивная частота: на похожих кадрах опрашиваем реже
                await asyncio.sleep(0.06 if frame_similar else 0.02)
    finally:
        if tts.mixer is not None:
            try:
                tts.mixer.stream.stop()
                tts.mixer.stream.close()
            except Exception as e:
                logger.warning("[AUDIO] Не удалось закрыть поток: %s", e)
        tts.stop_workers(threads)
        unregister_hotkeys()
