from gvr.subtitles import parse_subtitles, normalize_text

def test_character_name_ending_in_ii_is_recognized():
    parsed = parse_subtitles(["Донии: Не подходи."])
    assert [(item.character, item.text) for item in parsed] == [("Донии", "Не подходи.")]

def test_colons_inside_dialogue_are_preserved():
    parsed = parse_subtitles(["Джейсон: Он сказал: беги к выходу!"])
    assert parsed[0].text == "Он сказал: беги к выходу!"

def test_action_line_below_dialogue_is_not_appended():
    parsed = parse_subtitles(["Люсия: Нам пора уходить.", "Удерживайте E, чтобы открыть дверь"])
    assert len(parsed) == 1 and parsed[0].text == "Нам пора уходить."

def test_objectives_and_unlabelled_action_are_not_spoken():
    assert parse_subtitles(["[Нажмите E]", "Новая цель: доберитесь до выхода"]) == []

def test_multiple_speakers():
    parsed = parse_subtitles(["Джейсон: Идём.", "Люсия: Подожди.", "Донии: Я здесь."])
    assert [item.character for item in parsed] == ["Джейсон", "Люсия", "Донии"]

def test_normalization():
    assert normalize_text("Привет, МИР!") == "привет мир"

def test_character_dialogue_can_begin_with_an_imperative():
    parsed = parse_subtitles(["Джейсон: Нажмите на кнопку и уходите."])
    assert len(parsed) == 1
    assert parsed[0].text == "Нажмите на кнопку и уходите."
