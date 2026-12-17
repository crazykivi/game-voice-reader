"""Чистая логика работы с текстом субтитров: нормализация, дедуп, парсер.

Здесь нет Windows- и torch-зависимостей, поэтому модуль пригоден для pytest.
"""
from __future__ import annotations

import difflib
import re
from collections import deque
from collections.abc import Iterable
from functools import lru_cache

from . import config

TERMINAL_PUNCT = ('.', '!', '?', '…', ')')


def normalize_text(t: str) -> str:
    t = t.lower()
    t = re.sub(r'[^а-яёa-z0-9\s]', '', t)
    return re.sub(r'\s+', ' ', t).strip()


def is_already_spoken(phrase: str, history: deque, threshold: float = 0.90, exact_set=None) -> bool:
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
        # Подстроку учитываем только для достаточно длинных фраз, иначе короткое
        # «он»/«нет»/«да» глушит новую фразу («телефон»/«интернет»/«передача»)
        if len(norm_new) >= 6 and norm_new in old_norm:
            return True
        if len(old_norm) >= 6 and old_norm in norm_new:
            return True
        if difflib.SequenceMatcher(None, norm_new, old_norm).ratio() >= threshold:
            return True
    return False


def norms_similar(a: str, b: str) -> bool:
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


# Обратная совместимость с прежними приватными именами
_norms_similar = norms_similar


def pending_match(a: str, b: str) -> bool:
    """Строгое совпадение между кадрами, чтобы не подтверждать недописанный typewriter-префикс."""
    if a == b:
        return True
    if min(len(a), len(b)) < 6 or abs(len(a) - len(b)) > 2:
        return False
    return difflib.SequenceMatcher(None, a, b).ratio() >= 0.96


_pending_match = pending_match


@lru_cache(maxsize=4)
def compile_action_re(pattern: str) -> re.Pattern:
    return re.compile(pattern, re.IGNORECASE)


def get_action_re() -> re.Pattern:
    return compile_action_re(config.get_settings()["action_pattern"])


def default_ignore_labels() -> set[str]:
    return {str(s).lower() for s in config.get_settings()["ignore_labels"]}


def looks_like_character_name(s: str, ignore_labels=None) -> bool:
    """Отличает имя персонажа от обычного текста с двоеточием внутри."""
    labels = default_ignore_labels() if ignore_labels is None else {str(x).lower() for x in ignore_labels}
    s = s.strip(" []()«»\"'`")
    if not s or len(s) > 30:
        return False
    # Метка без букв (например, «19» из «19:45») не может быть именем персонажа
    if not any(ch.isalpha() for ch in s):
        return False
    low = s.lower()
    if low in labels or low in config.NON_NAME_WORDS:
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


_looks_like_character_name = looks_like_character_name


def is_action_line(line: str, action_re: re.Pattern | None = None) -> bool:
    action_re = action_re or get_action_re()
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
    if action_re.match(st):
        return True
    if re.search(r'\b(?:нажми(?:те)?|удерживай(?:те)?)\b', low) and any(
        k in low for k in ("кнопк", "клавиш", "чтобы", "продолж", "пропуст")
    ):
        return True
    if re.match(r'^(?:esc|enter|space|tab|shift|ctrl|alt|лкм|пкм)\b', low):
        return True
    return False


_is_action_line = is_action_line


def parse_subtitles(lines: Iterable, ignore_labels=None, action_re: re.Pattern | None = None) -> list[tuple[str, str]]:
    labels = default_ignore_labels() if ignore_labels is None else {str(x).lower() for x in ignore_labels}
    action_re = action_re or get_action_re()
    utterances: list[tuple[str, str]] = []
    current_char = ""
    current_text: list[str] = []

    def flush():
        nonlocal current_char, current_text
        if current_char and current_text:
            utter = " ".join(current_text).strip()
            if len(utter) >= 2:
                utterances.append((current_char, utter))
        current_text = []

    for raw_line in lines:
        raw_text = raw_line if isinstance(raw_line, str) else getattr(raw_line, "text", "")
        text = str(raw_text).replace('：', ':').replace('∶', ':').replace('︰', ':')
        line = re.sub(r'\s+', ' ', text).strip()
        if len(line) < 2:
            continue

        # Действия и UI-подсказки не озвучиваем; если под репликой начинается
        # действие — закрываем реплику, чтобы нижние строки не приклеивались к ней.
        if is_action_line(line, action_re):
            if current_char and current_text:
                flush()
                current_char = ""
            current_text = []
            continue

        if line.strip(' .!?…').lower() in labels:
            if current_char and current_text:
                flush()
                current_char = ""
            current_text = []
            continue

        split_match = re.match(r'^([^:;]{1,30}?)\s*[:;]\s*(.*)$', line)
        label = split_match.group(1).strip(" []()«»\"'`") if split_match else ""
        rest = split_match.group(2).strip() if split_match else ""
        label_low = label.lower()

        if split_match and label_low in labels:
            # HUD-метка со значением («Время: 03:00») не должна приклеиваться к активной реплике
            if current_char and current_text:
                flush()
                current_char = ""
            current_text = []
            continue

        is_speaker = False
        if split_match and label:
            if looks_like_character_name(label, labels):
                is_speaker = True
            elif label_low not in labels and label_low not in config.NON_NAME_WORDS:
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


def needs_confirmation(
    norm: str,
    phrase: str,
    pending: dict,
    confirm_frames: int = config.CONFIRM_FRAMES,
    high_confidence_min_len: int = config.HIGH_CONFIDENCE_MIN_LEN,
) -> int:
    """Сколько кадров нужно для подтверждения реплики.

    По умолчанию `confirm_frames`. Длинная законченная фраза (с терминальной
    пунктуацией), для которой не было pending-префикса (typewriter), может быть
    подтверждена с первого кадра.
    """
    if confirm_frames <= 1:
        return 1
    if len(norm) < high_confidence_min_len:
        return confirm_frames
    if not phrase.rstrip().endswith(TERMINAL_PUNCT):
        return confirm_frames
    for prev_norm in pending:
        if prev_norm != norm and prev_norm in norm:
            # Ранее видели недописанный префикс — это typewriter, ждём подтверждения
            return confirm_frames
    return 1
