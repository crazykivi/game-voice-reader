from gvr.config import AppConfig
from gvr.voices import VoicePreset, VoiceRegistry

def test_voice_assignments_persist(tmp_path):
    config = AppConfig(tmp_path)
    VoiceRegistry(config).assign("Джейсон", VoicePreset("aidar", "low", 124))
    preset = VoiceRegistry(config).get("Джейсон")
    assert (preset.speaker, preset.pitch, preset.rate) == ("aidar", "low", 124)

def test_invalid_area_is_rejected(tmp_path):
    config = AppConfig(tmp_path)
    config.save_area({"left": 1, "top": 2, "width": 1, "height": 5})
    assert config.load_area() is None
