"""Скачивает offline-комплект Silero TTS в models/silero для сборки exe.

Комплект: файлы репозитория Silero на закреплённом коммите (hubconf.py, models.yml,
src/silero/...) + модель v5_6_ru.pt + SHA256SUMS для проверки при запуске.
"""
from __future__ import annotations

import hashlib
import io
import os
import sys
import time
import urllib.request
import zipfile

for stream in (sys.stdout, sys.stderr):
    if hasattr(stream, "reconfigure"):
        stream.reconfigure(encoding="utf-8", errors="replace")

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
if ROOT not in sys.path:
    sys.path.insert(0, ROOT)

from gvr import config  # noqa: E402

MODEL_FILENAME = "v5_6_ru.pt"
MODEL_URL = f"https://models.silero.ai/models/tts/ru/{MODEL_FILENAME}"
MODEL_REL_PATH = os.path.join("src", "silero", "model", MODEL_FILENAME)
MODEL_DIR = os.path.join(ROOT, "models", "silero")


def download(url: str, timeout: int = 180) -> bytes:
    last_error: Exception | None = None
    for attempt in range(3):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "gvr-build"})
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return resp.read()
        except Exception as e:
            last_error = e
            print(f"[fetch] Попытка {attempt + 1}/3 не удалась ({url}): {e}")
            time.sleep(2 * (attempt + 1))
    assert last_error is not None
    raise last_error


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def main() -> int:
    repo, ref = config.SILERO_REPO.split(":", 1)
    archive_url = f"https://github.com/{repo}/archive/{ref}.zip"
    os.makedirs(MODEL_DIR, exist_ok=True)

    print(f"[fetch] Архив Silero: {archive_url}")
    with zipfile.ZipFile(io.BytesIO(download(archive_url))) as zf:
        for member in zf.infolist():
            if member.is_dir():
                continue
            parts = member.filename.split("/", 1)
            if len(parts) != 2:
                continue
            target = os.path.normpath(os.path.join(MODEL_DIR, parts[1]))
            if not target.startswith(os.path.normpath(MODEL_DIR) + os.sep):
                continue
            os.makedirs(os.path.dirname(target), exist_ok=True)
            with open(target, "wb") as out:
                out.write(zf.read(member))

    model_path = os.path.join(MODEL_DIR, MODEL_REL_PATH)
    if not os.path.isfile(model_path) or os.path.getsize(model_path) == 0:
        print(f"[fetch] Модель: {MODEL_URL}")
        data = download(MODEL_URL, timeout=600)
        os.makedirs(os.path.dirname(model_path), exist_ok=True)
        tmp_path = model_path + ".tmp"
        with open(tmp_path, "wb") as f:
            f.write(data)
        os.replace(tmp_path, model_path)

    required = (
        "hubconf.py",
        "models.yml",
        MODEL_REL_PATH,
    )
    lines = [f"{sha256_file(os.path.join(MODEL_DIR, rel))}  {rel.replace(os.sep, '/')}" for rel in required]
    with open(os.path.join(MODEL_DIR, "SHA256SUMS"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")
    print(f"[fetch] Готово: {MODEL_DIR} ({os.path.getsize(model_path) // (1024 * 1024)} МБ модель)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
