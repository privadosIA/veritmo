# Dashboard: guitar and keyboard in the split

Server change `split-six-by-engine`. Songs made with ACE-Step can also be split into guitar and keyboard.

- Offer "Guitar" and "Keyboard" in the split only when `GET /api/projects/{id}/songs/{track}/parts` lists them in `splittable`. They are not ticked by default: they make the split take about twice as long.
- Send them in `POST .../parts {"parts": [...]}` with no `prompt`, together with any of the four or alone (the four are made too if missing). This works on a song already split: it only adds the two and remakes `other`.
- Before the song exists (Create), use `split_parts[generator]` of `GET /api/music/engines`.
- Ask `GET .../parts/estimate?action=split&parts=...` with the names ticked: it counts the second separation.
- When the run ends, `absent: [{part, reason}]` in the view lists the ones the song does not have: say so ("this song has no piano; its sound stays in the rest") and do not show a track for them.
- `vocals`, `drums`, `bass` or `other` can be listed in `absent` **and** be in `parts` (an instrumental has an empty voice): show them as empty, do not offer to play or solo them, and keep them in the mix.
- `503` on the split means the 6-source weights are not installed; the message names the script.
- Removing guitar or keyboard (`DELETE .../parts/{part}`) puts its sound back in "other": reload the audio of `other` too.
