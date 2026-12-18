# Music studio: the plan

The owner (2026-12-17): Veritmo stays the central server. A music studio is built on it, first inside the full dashboard's Music section
(`dashboards-lab`, `libs/music-studio-kit`), then split into a dashboard of its own (`apps/music-studio`). Later, Veritmo can be installed trimmed
to what that dashboard needs. The ideas come from [`inikolax/remiqora`](https://github.com/inikolax/remiqora) (MIT, Python: ideas only).

## What Veritmo already has

- Engines: ACE-Step 1.5 through acestep.cpp, HeartMuLa and DiffRhythm2 as .NET ports.
- Tasks on an existing song: cover, cover without FSQ, repaint (a range), extract (a stem).
- Mixes of clips: start, gain, mute, fades, trims, a master gain and a loudness target, rendered with ffmpeg and cached.
- Demucs stems, Whisper words, tempo and key, LAION-CLAP listening, the library with stars and playlists, and covers.

## The new engines (checked 2026-12-17)

All three already have native C/C++ (GGML) runtimes, so they are added like acestep.cpp, not ported to .NET:

| Engine | Native runtime | Weights licence |
|---|---|---|
| **ACE Music V1 Flash** | `acemusic.cpp` (author of acestep.cpp, WIP) or the official C++/GGUF backend | Community licence: commercial use free up to a revenue limit; a music service for others needs its own licence |
| **YuE2-3B** | `yue2.cpp` (same author) or `audio.cpp`'s yue2; Q8 about 4.4 GB, so it fits 12 GB | CC BY-NC 4.0 (non-commercial; individual creators may sell their songs) |
| **Stable Audio 3** small, small-sfx, medium | `audio.cpp` (Apache-2.0) | Stability AI Community License |

## Phases

1. **The engines** (change `add-cpp-music-engines`): choose the runtimes, build them as components, catalog and licences, generators, measures.
2. **Arranger, takes and mix effects** (change `add-music-arranger-and-takes`). If acestep.cpp lacks the lego and complete tasks, the arranger leaves for its own change (`add-music-arranger`) and this one keeps takes, effects and stems.
3. **Notes**: a score (melody, chords) as an input, the editor in the dashboard, singing to it with ACE Music or YuE2. YuE2 already writes its own
   ABC score (phase 1 keeps it).
4. **Stable Audio 3 in the editor**: loops, one-shots, textures and inpainting inside the multitrack.
5. **The multitrack editor in the dashboard**: lanes, piano roll and drum grid, effects, export.
6. **The split**: `apps/music-studio` on `music-studio-kit`, and an installation profile with only the music components.

Each phase is its own OpenSpec change, written when the one before it is done, with its dashboard part as a request to `dashboards-lab`.

## Open

- Whether the music dashboard is public, private or paid, and its name.
