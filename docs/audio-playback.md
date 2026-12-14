# Audio playback

The internal/audio package plays PCM buffers returned by the TTS engine.

## Backend

Playback uses Oto v3. The library supports Windows without CGO and mixes multiple Player instances through one shared audio Context. The application creates one audio context and reuses it for all dialogue.

- Output: mono float32 PCM at 48 kHz.
- TTS output is resampled from its source sample rate to the output rate using linear interpolation.
- Every dialogue clip gets its own Oto Player. Overlapping clips are mixed by Oto.
- Completed players are periodically released.
- StopAll stops active clips; Close stops playback and suspends the shared audio context.
- Default output buffer is 80 ms.

## Resource behavior

Audio buffers are held only while playback is active. No separate audio service, external process, or native compiler is required for this backend. The TTS engine still synthesizes with its configured CPU thread count; audio playback is independent of the synthesis lock.

## Limitations

This package is the playback layer only. It does not schedule dialogue, decide which lines overlap, or make TTS synthesis parallel. Those decisions remain in the dialogue coordinator and voice runtime.
