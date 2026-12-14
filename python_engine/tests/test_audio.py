import numpy as np
from gvr.audio import AudioMixer

def test_pause_clears_tracks_and_invalidates_generation():
    mixer = AudioMixer()
    generation = mixer.generation
    assert mixer.add("Jason", "jason hello", np.ones(100, dtype=np.float32), generation)
    next_generation = mixer.pause()
    assert mixer.tracks == []
    assert not mixer.add("Lucia", "lucia hello", np.ones(100, dtype=np.float32), generation)
    assert mixer.resume() > next_generation

def test_mixer_caps_tracks_at_two():
    mixer = AudioMixer()
    generation = mixer.generation
    assert mixer.add("Jason", "jason one", np.ones(100, dtype=np.float32), generation)
    assert mixer.add("Lucia", "lucia two", np.ones(100, dtype=np.float32), generation)
    assert not mixer.add("Guard", "guard three", np.ones(100, dtype=np.float32), generation)

def test_same_character_cannot_interrupt_itself():
    mixer = AudioMixer(min_stagger=0)
    generation = mixer.generation
    assert mixer.add("Jason", "jason one", np.ones(100, dtype=np.float32), generation)
    assert not mixer.can_start("jason")
