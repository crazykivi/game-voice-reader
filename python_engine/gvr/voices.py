from __future__ import annotations
import re
from dataclasses import asdict, dataclass
from .config import AppConfig

SPEAKERS = ("aidar", "baya", "eugene", "kseniya", "xenia")

@dataclass
class VoicePreset:
    speaker: str = "eugene"
    pitch: str = "medium"
    rate: int = 120
    @classmethod
    def from_value(cls, value: dict) -> "VoicePreset":
        speaker = value.get("speaker", "eugene")
        if speaker not in SPEAKERS: speaker = "eugene"
        pitch = value.get("pitch", "medium")
        if pitch not in ("low", "medium", "high"): pitch = "medium"
        try: rate = max(80, min(160, int(value.get("rate", 120))))
        except (TypeError, ValueError): rate = 120
        return cls(speaker, pitch, rate)

def character_key(name: str) -> str:
    return re.sub(r"\s+", " ", name.casefold()).strip(" .:;[]()")

class VoiceRegistry:
    def __init__(self, config: AppConfig):
        self.config = config
        self.assignments = {character_key(name): VoicePreset.from_value(value) for name, value in config.load_voices().items() if isinstance(name, str) and isinstance(value, dict)}
        self.counters = {"male": 0, "female": 0}
        self.fixed = {"люсия": VoicePreset("kseniya", "medium", 120), "lucia": VoicePreset("kseniya", "medium", 120), "джейсон": VoicePreset("aidar", "medium", 120), "jason": VoicePreset("aidar", "medium", 120)}
        self.male = [VoicePreset("eugene", "medium", 120), VoicePreset("eugene", "low", 116), VoicePreset("aidar", "low", 122), VoicePreset("aidar", "high", 122)]
        self.female = [VoicePreset("xenia", "medium", 120), VoicePreset("baya", "medium", 120), VoicePreset("xenia", "high", 122), VoicePreset("baya", "low", 116)]
    def get(self, character: str) -> VoicePreset:
        key = character_key(character)
        if key in self.assignments: return self.assignments[key]
        if key in self.fixed: return self.fixed[key]
        first = key.split(" ", 1)[0] if key else ""
        female = first.endswith(("а", "я")) and len(first) > 2
        if any(word in key for word in ("женщина", "девушка", "бабушка", "официантка", "полицейская")): female = True
        if any(word in key for word in ("мужчина", "парень", "охранник", "полицейский", "бандит", "водитель")): female = False
        pool, counter = (self.female, "female") if female else (self.male, "male")
        preset = pool[self.counters[counter] % len(pool)]
        self.counters[counter] += 1
        self.assignments[key] = preset
        self.save()
        return preset
    def assign(self, character: str, preset: VoicePreset) -> None:
        key = character_key(character)
        if not key: raise ValueError("Имя персонажа не может быть пустым")
        self.assignments[key] = VoicePreset.from_value(asdict(preset)); self.save()
    def save(self) -> None:
        self.config.save_voices({name: asdict(preset) for name, preset in sorted(self.assignments.items())})
