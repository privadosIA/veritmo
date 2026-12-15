# Proposal: add-own-video-lyrics

## Why

With `add-own-song` a person can make a videoclip for a song of their own. The owner (2026-12-12) wants the same for a video of their own: put
its lyrics on it, timed word by word, as the videoclip and the music-motion pieces already do (karaoke, highlight, plain).

Almost everything exists:
- music-motion draws the verse over a video (`background`, the video track, `verse_style: karaoke`), lighting each word at the second it is sung,
  needing only Chrome and ffmpeg;
- the word timing hears the song and aligns it to the written lyrics;
- own songs exist.

Doing it today takes five separate steps, though:
1. upload the video twice (as a clip for the picture, as a source for its audio);
2. add the audio as an own song;
3. hear its words;
4. write a script whose single track item spans the whole video from second 0;
5. render.

Two things are also missing:
- the picture and the words only stay in sync if that item starts at 0 with speed 1 and is never moved;
- the result's sound is the audio re-encoded, not the video's own.

## What changes

- **One route**: `POST /api/projects/{id}/songs/own-video`. It takes a video already kept in the project (uploaded as a clip), a title, the lyrics
  (pasted, or heard), the style of the verse, an optional music-motion preset and the rights confirmation. It does the steps above in one go:
  - it extracts the video's audio losslessly to a WAV source;
  - it adds that WAV as an own-song track linked to the video;
  - it hears the words;
  - it creates a music-motion piece at the video's size and frame rate, with the video as one locked item of its track from 0 to the end, and a
    script of lyric parts over it.

  The person then reviews the words (the existing hand edits), changes the design if they want, and renders with the existing route.
- **Locked to the picture**: the item made from the person's video always runs from second 0 at speed 1. Moving, trimming or re-speeding it, or
  dropping it in a proposal, is refused, so the words keep the time of the picture.
- **The video's own sound**: the render of such a piece takes the video's original audio stream as its sound, copied without re-encoding when the
  output container allows it (else encoded once at high quality). The rendered file therefore sounds exactly like the video.
- **Rights and provenance as for own songs**: `rights_confirmed` is required (about the video, its music and its lyrics). The song is `origin: own`.
  The recipe names the video (title, hash, length) as a source to bring.
- **Dashboard**: a request to `dashboards-lab` for "Letra sobre tu vídeo": upload, lyrics or "Transcribir", style, preset, rights box, review of the
  words, render.

## Out of scope

- Generating any new picture (that is the videoclip); here the person's video is the only picture.
- Cutting the video into several items, or mixing it with other clips in the same piece (the existing track allows it, but not for the locked item;
  a later change can add it).
- Videos with no audio (`422`): with nothing to hear, there is nothing to time.
- Translating the lyrics or showing two languages.

## Parity criterion

Not applicable (new feature). Checked on a real video of the owner's:
- its rendered copy has the same length and an identical audio stream (stream hash);
- the karaoke word is lit within one frame of the time the word timing gives for it.
