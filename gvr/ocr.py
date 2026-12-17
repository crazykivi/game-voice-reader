"""OCR-подготовка кадров: декодирование BGRA, grayscale, перцептивная подпись."""
from __future__ import annotations

from . import config


def preprocess_for_ocr(pil_img):
    # OCR хорошо читает чёткий шрифт и в 1:1; апскейл только раздувает кадр и тормозит OCR
    if pil_img.mode != 'L':
        pil_img = pil_img.convert('L')
    return pil_img


def decode_bgra_frame(img):
    """Декодирует кадр mss в grayscale PIL-изображение.

    mss возвращает сырые байты в порядке BGRA (4 байта/пиксель). Декодируем как
    RGBA с raw-порядком каналов 'BGRA', затем переводим в L (L ← BGRX-веса).
    """
    from PIL import Image

    return Image.frombytes('RGBA', img.size, img.bgra, 'raw', 'BGRA').convert('L')


def frame_signature(pil_img):
    """Даунскейл в grayscale до небольшого массива для перцептивного сравнения кадров."""
    import numpy as np
    from PIL import Image

    if pil_img.mode != 'L':
        pil_img = pil_img.convert('L')
    resized = pil_img.resize(config.FRAME_SIG_SIZE, Image.BILINEAR)
    return np.asarray(resized, dtype=np.int16)


def frames_similar(sig, last_sig, threshold: float = config.FRAME_DIFF_THRESHOLD) -> bool:
    if sig is None or last_sig is None:
        return False
    import numpy as np

    return float(np.abs(sig - last_sig).mean()) <= threshold
