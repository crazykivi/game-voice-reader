from __future__ import annotations
import json, os, sys, tempfile
from pathlib import Path
from typing import Any

def runtime_dir() -> Path:
    return Path(sys.executable).resolve().parent if getattr(sys, "frozen", False) else Path(__file__).resolve().parents[2]

def load_json(path: Path, default: Any) -> Any:
    try:
        with path.open("r", encoding="utf-8") as stream: return json.load(stream)
    except (OSError, ValueError, TypeError): return default

def save_json(path: Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, temporary = tempfile.mkstemp(prefix=path.name, suffix=".tmp", dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as stream:
            json.dump(value, stream, ensure_ascii=False, indent=2); stream.flush(); os.fsync(stream.fileno())
        os.replace(temporary, path)
    except BaseException:
        try: os.unlink(temporary)
        except OSError: pass
        raise

class AppConfig:
    def __init__(self, root: Path | None = None):
        self.root = root or runtime_dir()
        self.area_path, self.voices_path, self.settings_path = self.root / "area.json", self.root / "voices.json", self.root / "settings.json"
    def load_area(self) -> dict | None:
        area = load_json(self.area_path, None)
        if not isinstance(area, dict): return None
        try: values = {key: int(area[key]) for key in ("left", "top", "width", "height")}
        except (KeyError, TypeError, ValueError): return None
        return values if values["width"] >= 10 and values["height"] >= 10 else None
    def save_area(self, area: dict) -> None:
        save_json(self.area_path, {key: int(area[key]) for key in ("left", "top", "width", "height")})
    def load_voices(self) -> dict:
        value = load_json(self.voices_path, {})
        return value if isinstance(value, dict) else {}
    def save_voices(self, voices: dict) -> None: save_json(self.voices_path, voices)
    def load_settings(self) -> dict:
        value = load_json(self.settings_path, {})
        return value if isinstance(value, dict) else {}
