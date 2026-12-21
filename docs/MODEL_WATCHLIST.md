# Models to watch

Models and add-ons seen by the owner that could improve Veritmo, written down so they are not lost. Nothing listed here is in the catalog yet. Each entry
says what it would give, what it needs before it can enter, and where it would go. An entry enters the catalog through a change of its own, after
the videoclip main path (`improve-videoclip-shots`: chop, prompts, picture, animation, assembly) works end to end.

Rules for every entry: it must run through the engines Veritmo already ships (stable-diffusion.cpp, llama.cpp, the .NET ports), never Python; its
licence is read and written in `docs/MODEL_LICENCES.md`; a licence with conditions (territory, non-commercial, gated weights) gets an explicit
acceptance, like Stable Fast 3D and MiniMax H3, and is never preselected nor shipped in an image.

Ideogram 4.6 dev (a Retouch engine with several references, measured on 16 GB and 12 GB cards) and the MiniMax H3 Anime2Realism LoRA
(a catalog entry that needs the MiniMax H3 acceptance, with several LoRAs per animation) went into the catalog through `add-ideogram-and-multi-lora`;
their licences are in `docs/MODEL_LICENCES.md`. What is left to watch:

## A person mask with a clean licence (replaces `u2net_human_seg`)

- **What**: the person-segmentation model of the video-edit tools (`vision-video-edit`, `u2net_human_seg.onnx`, used by the person mask) is a **component to
  replace**: its weights are Apache-2.0/MIT but it was trained on the Supervisely Person Dataset, which is licensed for non-commercial use only. The owner's
  rule for auxiliary components (the one that replaced DWPose's and BiSeNet's training sets in the lip-sync work) is that a research-only or
  non-commercial training set is replaced, not used. Depth Anything V2 **Small** (Apache-2.0) stays.
- **Would need**: a person or salient-object segmentation model whose weights and training data are both commercial-friendly, small enough to run
  on the CPU in the .NET service (`dotnet/videovision`) through ONNX; measure it against `u2net_human_seg` on the same clips (edge quality, hair, hands,
  time per frame); then swap the file of the catalog entry and drop this note.
- **Until then**: the entry says its commercial use is not confirmed, and the person-mask tools keep working for personal use.

## Several context frames for H3 (continuity between clips)

- **What**: the idea of `geiru_context_suite` / `ComfyUI-H3-Motion-Context` (ComfyUI nodes, **GPL: ideas only, never their code**): each H3 clip
  continues from several of the previous clip's last frames as context, not just one, with the sequence anchored to a starting picture and some
  noise on the inherited frames.
- **Where it stands**: the anchor half is in Veritmo already, done our own way (`continuous` refreshes each chained clip's first frame from the
  cast's reference with Kontext; `improve-videoclip-shots` 3.4, option E, the winner over the plain chain and the keyframes). The several-frames half
  was not tried: stable-diffusion.cpp gives H3 a first and a last frame only, not a sequence of context frames (Wan VACE could, with its control
  video).
- **Would need**: sd.cpp passing a run of context frames to H3 (watch its releases), then a test on the same "El faro" section against option E
  (cuts, jumps inside clips, face drift).

## Story to film (idea of `local-director`)

- Now the change `openspec/changes/add-story-to-film` (written 2026-12-16): a story becomes a film with beats, dialogue, a voice per character,
  costumes and a score, reusing the videoclip's director. The idea came from
  [`ratneshjha/local-director`](https://github.com/ratneshjha/local-director) (MIT; ideas only).

## Film styles drawn in code (idea of `lemo-opuscar`)

- **What**: [`lemomo-ai/lemo-opuscar`](https://github.com/lemomo-ai/lemo-opuscar) (the owner has a fork, `jsuero286/lemo-opuscar`; noted 2026-12-20) is a library of
  99 film styles for Claude Code, in 15 categories (painting, cartoons, line diagrams, 3D and miniature…). Each style is a style prompt (`STYLE.md`) with a demo
  film drawn in code: canvas and WebGL pages rendered frame by frame, no video model. It also has guides for directing and technique (`DIRECTOR.md`,
  `TECHNIQUE.md`) and a way to make one's own styles.
- **Why here**: it is the same idea as the HyperFrames of the music mode (HTML drawn and rendered to video). A catalog of styles would give the videoclip
  and story to film (`add-story-to-film`) a "look" to choose (watercolour, line diagram, miniature…) applied by the director to every piece.
- **Licence** (read 2026-12-20): code MIT; the guides and the style prompts CC BY-NC 4.0 (no use in a product or service for commercial advantage without the
  author's licence); demo films, posters and stills CC BY 4.0; films made with it belong to whoever makes them. Versions before 2.0.0, and forks of them, keep
  the licence they were published under: check which version the fork is.
- **How it would be used**: the code and techniques may be taken (MIT). The style prompts are **not copied** into Veritmo: its styles are written by us,
  taking only the idea of each one. Python 3.11+ is only for one film driven through Blender; the rest is Node and ffmpeg, so a port fits the no-Python rule.
- **When**: after `add-story-to-film`, as its style catalog, or with the next HyperFrames work.

## A song sung with the person's own voice (singing voice conversion)

- **What** (owner, 2026-12-20): the vocals of a song made by Veritmo, sung with the person's own voice. With song parts (`add-song-parts`) it fits as one more
  action on the `vocals` part: convert it with a short recording of the person (10 to 30 s) and put the result back as a new take of that part. The audio
  reference of ACE-Step (`reference`) only steers the timbre of a new song; it does not do this.
- **Licences checked** (2026-12-20). No candidate is both clean and zero-shot:
  - **YingMusic-SVC**: its repo says MIT for the code, but it is built on Seed-VC, whose weights went from MIT to **GPL-3.0**; the licence of its own weights is
    not stated. A port would translate GPL-derived code (against the rule: ideas only from GPL code). Best quality for real songs; not usable as code.
  - **Vevo1.5 and Vevo2** (Amphion): zero-shot singing conversion and synthesis, several languages, but the weights are **CC BY-NC-ND 4.0** (a mirror that says MIT
    is wrong). Personal use only; never in a product or service for others.
  - **FreeSVC**: multilingual (Spanish from speech data only), **CC BY-NC-SA 4.0**. Same limit.
  - **SoulX-Singer**: **Apache-2.0**, clean, but it is synthesis from lyrics and a score, trained for Mandarin, English and Cantonese: no Spanish.
  - **RVC**: code **MIT**, inference already exported to ONNX by others (HuBERT content, RMVPE pitch). Not zero-shot: it needs a model trained on about ten minutes
    of the person's singing, and the trainer is Python. Its weakness with harmonies matters less here, because it would convert the clean `vocals` part.
- **Paths**:
  1. **Clean (public, could be paid)**: RVC inference in .NET or through ONNX, with a voice model the person brings (`.pth` or `.onnx`), trained outside Veritmo at
     first; a training port later if it is worth it. Licences of each base file (HuBERT, RMVPE) checked before.
  2. **Best quality, personal only**: YingMusic-SVC or Vevo2 in a private build that is never distributed (GPL obligations and NC terms apply on distribution and
     commercial use). Never in the public repo, in an image or in anything paid.
- **Not measured yet**: a conversion on the 4070 (the server's session can do it with the Python reference, outside the product, as a measure only).
- **Rules it would need**: the voice must be the person's own or used with consent, confirmed by the person (like `rights_confirmed` of an own song) and never
  defaulted; the recording stays in the project's sources.
- **Next step**: a short study (licences, a port estimate, one measured conversion on the 4070) before a change.

## Music engines and ideas from `remiqora`

- **What**: [`inikolax/remiqora`](https://github.com/inikolax/remiqora) (MIT, Vue 3 + FastAPI, so Python; about 400 stars on 2026-12-17) is a local
  music studio over several engines: ACE-Step 1.5, YuE2-3B, ACE Music V1 Flash and Stable Audio 3. Around them it has Demucs stems, audio-to-MIDI, a
  notes editor (piano roll and score), a multitrack DAW with an AI arranger, ACE-Step LoRA training in the browser, covers with Z-Image Turbo
  through stable-diffusion.cpp, A/B comparison of takes, and 20 languages. Ideas only: its code is Python.
- **Engines Veritmo does not have**:
  - **YuE2-3B**: full songs with vocals, a symbolic score plan before the audio, sings to given notes, continues a take.
  - **ACE Music V1 Flash**: songs with vocals up to 10 minutes, sings to given notes, covers a track's melody and chords.
  - **Stable Audio 3**: instrumentals and sound effects in seconds.
  - **Would need for each**: its licence (weights and code) checked against the catalog rules; a C++ port (as acestep.cpp) or a .NET port (as
    HeartMuLa and DiffRhythm2); a measure on the 12 and 16 GB cards.
- **Ideas for the music mode**:
  - **Sing to given notes**: a melody (MIDI, a piano roll, or taken from a recording) sung with the lyrics. This is strong for the person's own songs.
    It needs an engine that takes notes (YuE2, ACE Music).
  - **An arranger**: add a part (drums, bass, strings) that fits the chosen tracks, or repaint or continue a section, instead of regenerating the
    whole song. ACE-Step's extract and add tasks are a start.
  - **Compare takes A/B** of one song at the same position, star the best and drop the others.
- **When**: now, as the plan `docs/MUSIC_STUDIO_PLAN.md` (owner, 2026-12-17); phase 1 is the change `add-cpp-music-engines` (native runtimes exist for all three engines).

## A music dashboard on Veritmo, and Veritmo trimmed by profile

- **What** (owner, 2026-12-17): Veritmo stays the central server. A dashboard only for music is built on it, with the parts from `remiqora`'s
  section: the new engines, the notes editor to sing to a melody, the arranger, a multitrack editor with effects and export, take comparison, and
  the library. Later, Veritmo can be installed trimmed to the parts a dashboard needs.
- **Order** (owner): first build everything inside the full dashboard (`dashboards-lab`, `libs/music-studio-kit`, shown in the full dashboard's
  Music section), then split it into the music dashboard (`apps/music-studio` already exists as its start). The two share the kit, so nothing is
  duplicated.
- **Trimmed Veritmo**: no second server. An installation profile picks the components (the installer already offers optional features, and the
  editions already split public and private): the music engines, the library, the song analysis and what the music dashboard calls.
- **Open**: whether the music dashboard is public, private or paid; its name.
- **When**: phase 6 of `docs/MUSIC_STUDIO_PLAN.md`.
