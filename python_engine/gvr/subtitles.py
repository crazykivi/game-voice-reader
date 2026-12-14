from __future__ import annotations
import re, unicodedata
from dataclasses import dataclass

IGNORE_LABELS = {"задание", "миссия", "цель", "подсказка", "управление", "внимание", "ошибка", "время", "счет", "счёт", "итог", "награда", "статус", "объектив", "инструкция", "обновление задания", "новая цель"}
ACTION_PREFIXES = ("нажмите", "удерживайте", "нажать", "удерживать", "нажми", "зажми", "используйте", "использовать", "press ", "hold ", "use ", "click ")
NAME_RE = re.compile(r"^[\wА-Яа-яЁё][\wА-Яа-яЁё .’'\-()\[\]]{0,30}$", re.UNICODE)
SPACE_RE = re.compile(r"\s+")

@dataclass(frozen=True)
class Utterance:
    character: str
    text: str

def normalize_text(value: str) -> str:
    value = unicodedata.normalize("NFKC", value).casefold()
    value = re.sub(r"[^а-яёa-z0-9\s]", " ", value)
    return SPACE_RE.sub(" ", value).strip()

def is_action_line(value: str) -> bool:
    text = value.strip().casefold()
    if not text: return True
    if text.startswith(("[", "(", "<")) and text.endswith(("]", ")", ">")): return True
    if any(text.startswith(prefix) for prefix in ACTION_PREFIXES): return True
    if re.match(r"^(?:[a-zа-яё]\s*\+\s*){1,3}[a-zа-яё]$", text): return True
    return False

def parse_subtitles(lines: list[str] | tuple[str, ...]) -> list[Utterance]:
    """Accept explicit speaker labels only; preserve colons inside dialogue."""
    result = []
    for raw in lines:
        line = SPACE_RE.sub(" ", str(raw)).strip()
        if len(line) < 2 or is_action_line(line): continue
        positions = [index for index in (line.find(":"), line.find(";")) if index >= 0]
        if not positions: continue
        delimiter = min(positions)
        if delimiter < 1: continue
        label, body = line[:delimiter].strip(" []()\t"), line[delimiter + 1:].strip()
        if not label or not body or len(label) > 32 or len(label.split()) > 4: continue
        if not NAME_RE.fullmatch(label) or is_action_line(label) or normalize_text(label) in IGNORE_LABELS: continue
        if body.startswith(("[", "(")) and body.endswith(("]", ")")): continue
        if len(normalize_text(body)) < 2: continue
        result.append(Utterance(label, SPACE_RE.sub(" ", body).strip()))
    return result
