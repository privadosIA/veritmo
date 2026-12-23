# Design

## D1. More songs before anything

The decision comes from **one** ACE-Step song. Listen first to four more, of different styles (one with electric guitar, one with piano and guitar together, one electronic without either, one with drums in front). If two or more come out dirty, stop: it stays at four.

## D2. The four do not change

The six-source model is not used for vocals, drums and bass: the four of today come from the four-source model and stay **byte for byte the same**. The second pass gives only `guitar` and `keyboard` (its piano), and
`other` becomes *what is left*: the rest of today minus those two. So the parts still add up to the song exactly, and a song already split gets the two more without touching the takes the person changed.

Compare it with running the second pass on the rest alone instead of on the whole song, and keep the one that sounds better.

**Decided (1.2, heard by the owner on 2026-12-22):** it is offered for ACE-Step songs, with **way A**: the six-source model on the whole song.

## D3. A part with nothing in it

A song without piano gives a track of remains. When the energy of `guitar` or `keyboard` against the song is under a threshold (measured in D1, with the electronic song), the part is not made, its sound stays in the rest, and the answer says so.

## D4. By engine

- One table in the code: engine of the song → parts its split can give. Today only `acestep` has the two more. HeartMuLa, DiffRhythm2, YuE2, Stable Audio and uploads have the four. Adding one is a line, with its listening written next to it.
- `GET .../songs/{track}/parts` answers `splittable: [...]` for that song. The options of the generators say the same by engine, so that Create can offer it before the song exists.
- `POST .../parts {parts: ["guitar","keyboard"]}` with no `prompt` is accepted when they are in `splittable`, makes the four too if they are missing, and counts the second pass in the estimate.
- The same for a song created with its parts apart. An edited song keeps the engine it was made with.
- Undoing the split takes these two away too. Taking out only them puts their sound back in the rest.

## D5. The weights

Which file, its size, its SHA-256 and **its licence**, written in `THIRD_PARTY.md` before it enters the catalog. If it does not allow it, stop and tell the owner. If they are not installed, `splittable` still says what could be and the `503` names the download.

## Measured in 1.1 (2026-12-22)

**The weights (D5).** `ggml-model-htdemucs-6s-f16.bin`, 54,855,129 bytes, SHA-256 `09704f4ceae204e56e77d5eefd6ac71d7275be81fd507e6913371d59abcee856`, from the dataset
[Retrobear/demucs.cpp](https://huggingface.co/datasets/Retrobear/demucs.cpp) on Hugging Face, which declares **MIT** (read on 2026-12-22; the code of Demucs is MIT too). The training data of htdemucs includes MUSDB18, whose licence
is for non-commercial research, and the authors of Demucs say the piano source "is not working great". `demucs.cpp` takes the file as it is. Not legal advice.

**Four more ACE-Step songs** (2:00, `acestep-v15-xl-turbo` with the 1.7B language model, made with the engine itself, no project), and the one measured before. Way A: the six-source model on the whole song. Way B: on the
`other` of the four-source model. Levels in dB against the song; `resto` is the four-source `other` minus both.

| Song | Way A guitar / piano / resto | Way B guitar / piano / resto |
|---|---|---|
| 4, rock with electric guitar | -6 / -36 / -14 | -6 / -36 / -16 |
| 5, piano and acoustic guitar | -12 / -8 / -5 | -13 / -8 / -5 |
| 6, electronic with neither | -35 / -42 / -4 | -24 / -42 / -4 |
| 7, drums in front, some guitar | -5 / -39 / -16 | -6 / -40 / -19 |
| 1, the one of before | -16 / -18 / -4 | -16 / -20 / -4 |

The four-source `other` of those songs is -5, -2, -4, -5 and -3 dB. The six parts add up to the same as the four (the sum is by construction): the difference with the song is that of the four-source split, -25 to -34 dB.

**For D3**, if way A is chosen: what is there measures -5 to -18 dB and what is not, -35 to -42, so a threshold near **-28 dB** tells them apart in these five. With way B the electronic song gives -24 dB of guitar that is not
there, and the margin is much narrower.

**Times** (CPU, 16 threads): the four-source split 94 s and each six-source pass 94 s for a 2:00 song, so the second pass about doubles the separation, the same either way. Making each song took 13 to 15 s on the GPU.

In the song of piano and guitar, way A's `resto` reaches 1.01 of full scale (it would clip very slightly); way B's, 0.89.

Whether it sounds clean is for the owner (1.2): nothing here was listened to.

## Built in group 2 (2026-12-22)

- **Way A** (the second pass on the whole song), by the owner's listening.
- **Absent parts are known only in the run.** The `POST` cannot say it, so the run leaves `<track>.absent` next to the exports, the parts mix and the stems treat that clip as silent, and `GET .../parts` lists it in `absent`.
- **Taking one out** adds its exported audio back into the exported rest, with no new separation, so `DELETE` still answers at once. With `mp3` as the project's format that is one more encoding of the rest; a later run makes it again from the stems.
- **A repaint** has the engine of the song it was made from; any other task has the project's.
- **The four too (2026-12-22).** Same measure and threshold (-28 dB of mean energy). Measured: empty, the voice of `tutorial-sampler` -32.6, the bass of `rincon2` -58.2 (against the sum of its parts); the faintest one present, the drums of `rincon2`, -20.5. Their track is kept.
