"""Выделение области экрана и сохранение area.json."""
from __future__ import annotations

import json
import logging
import os

from . import config

logger = logging.getLogger("gvr")

AREA_FILE = config.AREA_FILE
MIN_AREA_SIZE = config.MIN_AREA_SIZE


def _enable_dpi_awareness() -> None:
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


def is_valid_area(area) -> bool:
    if not isinstance(area, dict):
        return False
    for key in ("left", "top", "width", "height"):
        val = area.get(key)
        if isinstance(val, bool) or not isinstance(val, int):
            return False
    return area["width"] > 0 and area["height"] > 0


_is_valid_area = is_valid_area


def make_area(x1: int, y1: int, x2: int, y2: int, min_size: int = MIN_AREA_SIZE) -> dict | None:
    """Строит область из координат drag; клик без протяжки (меньше min_size) отбраковывается."""
    width = abs(x2 - x1)
    height = abs(y2 - y1)
    if width < min_size or height < min_size:
        return None
    return {
        "left": min(x1, x2),
        "top": min(y1, y2),
        "width": width,
        "height": height,
    }


def area_within_monitors(area) -> bool:
    """Проверяет, что сохранённая область попадает в текущий виртуальный экран."""
    try:
        import mss
        with mss.MSS() as sct:
            mon = sct.monitors[0]
    except Exception as e:
        logger.warning("[AREA] Не удалось проверить область по мониторам: %s", e)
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


_area_within_monitors = area_within_monitors


def select_area():
    import tkinter as tk

    _enable_dpi_awareness()
    try:
        import mss
        with mss.MSS() as sct:
            mon = sct.monitors[0]
    except Exception as e:
        logger.warning("[AREA] Не удалось получить границы мониторов: %s", e)
        mon = None

    root = tk.Tk()
    root.attributes("-alpha", 0.3, "-topmost", True)
    root.configure(background='black')
    if mon is not None:
        # Оверлей на весь виртуальный экран (координаты могут быть отрицательными)
        root.geometry(f"{mon['width']}x{mon['height']}+{mon['left']}+{mon['top']}")
    canvas = tk.Canvas(root, cursor="cross", bg="black", highlightthickness=0)
    canvas.pack(fill=tk.BOTH, expand=True)

    coords = {'x1': 0, 'y1': 0, 'x2': 0, 'y2': 0}
    start = {'lx': 0, 'ly': 0}
    rect = None
    cancelled = False

    def on_press(event):
        start['lx'], start['ly'] = event.x, event.y
        coords['x1'], coords['y1'] = event.x_root, event.y_root
        nonlocal rect
        rect = canvas.create_rectangle(event.x, event.y, event.x, event.y, outline='red', width=2)

    def on_drag(event):
        if rect:
            canvas.coords(rect, start['lx'], start['ly'], event.x, event.y)

    def on_release(event):
        coords['x2'], coords['y2'] = event.x_root, event.y_root
        root.destroy()

    def on_cancel(event):
        nonlocal cancelled
        cancelled = True
        root.destroy()

    canvas.bind("<ButtonPress-1>", on_press)
    canvas.bind("<B1-Motion>", on_drag)
    canvas.bind("<ButtonRelease-1>", on_release)
    root.bind("<Escape>", on_cancel)

    # Периодический no-op callback, чтобы Python успевал обрабатывать Ctrl+C в mainloop
    def _tick():
        root.after(100, _tick)
    root.after(100, _tick)

    try:
        root.mainloop()
    except KeyboardInterrupt:
        try:
            root.destroy()
        except Exception:
            pass
        raise

    if cancelled:
        return None

    area = make_area(coords['x1'], coords['y1'], coords['x2'], coords['y2'])
    if area is None:
        width = abs(coords['x2'] - coords['x1'])
        height = abs(coords['y2'] - coords['y1'])
        logger.warning("[AREA] Слишком маленькое выделение (%dx%d), область не сохранена", width, height)
        return None

    config.atomic_write_json(AREA_FILE, area)
    return area


def get_area():
    if os.path.exists(AREA_FILE):
        try:
            with open(AREA_FILE, encoding="utf-8") as f:
                saved_area = json.load(f)
            if not is_valid_area(saved_area) or not area_within_monitors(saved_area):
                raise ValueError("invalid area")
            while True:
                logger.info(
                    "\nНайдена область: %sx%s (X:%s, Y:%s)",
                    saved_area['width'], saved_area['height'],
                    saved_area['left'], saved_area['top'],
                )
                try:
                    choice = input("Enter — использовать её, 'n' — выделить заново: ").strip().lower()
                except (KeyboardInterrupt, EOFError):
                    raise KeyboardInterrupt from None
                if choice == "":
                    return saved_area
                if choice == "n":
                    break
                logger.info("Введите Enter или 'n'.")
        except KeyboardInterrupt:
            raise
        except Exception as e:
            logger.warning("[AREA] Сохранённая область не подходит: %s", e)
    logger.info("\nВыделите мышкой зону субтитров на экране (Esc — отмена)...")
    while True:
        area = select_area()
        if area is not None:
            return area
        try:
            answer = input("Выделение отменено. Enter — попробовать ещё раз, q — выход: ").strip().lower()
        except (KeyboardInterrupt, EOFError):
            raise KeyboardInterrupt from None
        if answer == "q":
            raise KeyboardInterrupt
